package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func (a *App) client() (*Client, error) {
	token := resolveToken(a.tokenFlag, a.config)
	if token == "" {
		return nil, errors.New("未登录；先运行 hotpotato login，或设置 HP_TOKEN")
	}
	return NewClient(resolveServer(a.serverFlag, a.config), token), nil
}

func (a *App) login(args []string) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	server := fs.String("server", "", "API 地址")
	clientName := fs.String("client-name", "hotpotato CLI", "设备名称")
	noBrowser := fs.Bool("no-browser", false, "不自动打开浏览器")
	if err := fs.Parse(args); err != nil {
		return err
	}
	baseURL := resolveServer(firstNonEmpty(*server, a.serverFlag), a.config)
	anonymous := NewClient(baseURL, "")
	var authorization DeviceAuthorization
	if err := anonymous.Do(a.ctx, "POST", "/api/cli/device", nil,
		map[string]string{"client_name": *clientName}, &authorization); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "在浏览器打开 %s\n输入确认码：%s\n", authorization.VerificationURI, authorization.UserCode)
	if !*noBrowser {
		openBrowser(authorization.VerificationURI)
	}
	interval := time.Duration(authorization.Interval) * time.Second
	if interval < time.Second {
		interval = 5 * time.Second
	}
	deadline := time.Now().Add(time.Duration(authorization.ExpiresIn) * time.Second)
	for {
		if time.Now().After(deadline) {
			return errors.New("设备码已过期，请重新 login")
		}
		select {
		case <-a.ctx.Done():
			return a.ctx.Err()
		case <-time.After(interval):
		}
		var token DeviceToken
		err := anonymous.Do(a.ctx, "POST", "/api/cli/token", nil,
			map[string]string{"device_code": authorization.DeviceCode}, &token)
		if err == nil && token.AccessToken != "" {
			a.config.Server = baseURL
			a.config.Token = token.AccessToken
			client := NewClient(baseURL, token.AccessToken)
			var me Me
			if err := client.Do(a.ctx, "GET", "/api/me", nil, nil, &me); err != nil {
				return err
			}
			workspace := resolveWorkspace(a.workspaceFlag, a.config)
			matched := false
			for _, membership := range me.Memberships {
				if membership.WorkspaceSlug == workspace {
					matched = true
					break
				}
			}
			if !matched && len(me.Memberships) > 0 {
				workspace = me.Memberships[0].WorkspaceSlug
			}
			a.config.Workspace = workspace
			if err := saveConfig(a.configPath, a.config); err != nil {
				return fmt.Errorf("保存登录信息失败: %w", err)
			}
			fmt.Fprintf(a.stdout, "已登录 %s，默认工作区 %s\n", me.User.Email, workspace)
			return nil
		}
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			return err
		}
		switch apiErr.Code {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 2 * time.Second
		case "access_denied":
			return errors.New("用户在浏览器中拒绝了授权")
		case "expired_token", "invalid_device_code":
			return errors.New("设备码已失效，请重新 login")
		default:
			return err
		}
	}
}

func (a *App) logout() error {
	a.config.Token = ""
	if err := saveConfig(a.configPath, a.config); err != nil {
		return err
	}
	fmt.Fprintln(a.stdout, "已清除本地 token")
	return nil
}

func (a *App) whoami() error {
	client, err := a.client()
	if err != nil {
		return err
	}
	var me Me
	if err := client.Do(a.ctx, "GET", "/api/me", nil, nil, &me); err != nil {
		return err
	}
	if a.json {
		return a.printJSON(me)
	}
	fmt.Fprintf(a.stdout, "%s <%s>\n", me.User.DisplayName, me.User.Email)
	for _, membership := range me.Memberships {
		fmt.Fprintf(a.stdout, "  %-20s %s (%s)\n",
			membership.WorkspaceSlug, membership.WorkspaceName, membership.Role)
	}
	return nil
}

func (a *App) workspace(args []string) error {
	if len(args) == 0 {
		return errors.New("用法: hotpotato workspace list|use <slug>")
	}
	switch args[0] {
	case "list":
		client, err := a.client()
		if err != nil {
			return err
		}
		var me Me
		if err := client.Do(a.ctx, "GET", "/api/me", nil, nil, &me); err != nil {
			return err
		}
		if a.json {
			return a.printJSON(me.Memberships)
		}
		current := resolveWorkspace(a.workspaceFlag, a.config)
		for _, membership := range me.Memberships {
			marker := " "
			if membership.WorkspaceSlug == current {
				marker = "*"
			}
			fmt.Fprintf(a.stdout, "%s %-20s %s (%s)\n",
				marker, membership.WorkspaceSlug, membership.WorkspaceName, membership.Role)
		}
		return nil
	case "use":
		if len(args) < 2 {
			return errors.New("用法: hotpotato workspace use <slug>")
		}
		client, err := a.client()
		if err != nil {
			return err
		}
		var me Me
		if err := client.Do(a.ctx, "GET", "/api/me", nil, nil, &me); err != nil {
			return err
		}
		slug := strings.TrimSpace(args[1])
		for _, membership := range me.Memberships {
			if membership.WorkspaceSlug == slug {
				a.config.Workspace = slug
				if a.config.Server == "" {
					a.config.Server = resolveServer(a.serverFlag, a.config)
				}
				if err := saveConfig(a.configPath, a.config); err != nil {
					return err
				}
				fmt.Fprintf(a.stdout, "默认工作区已设为 %s\n", slug)
				return nil
			}
		}
		return fmt.Errorf("你不是工作区 %s 的成员", slug)
	default:
		return fmt.Errorf("未知 workspace 子命令 %q", args[0])
	}
}

func openBrowser(target string) {
	var command string
	var args []string
	switch runtime.GOOS {
	case "windows":
		command, args = "rundll32", []string{"url.dll,FileProtocolHandler", target}
	case "darwin":
		command, args = "open", []string{target}
	default:
		command, args = "xdg-open", []string{target}
	}
	_ = exec.Command(command, args...).Start()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func decodeRaw(raw json.RawMessage) any {
	var value any
	_ = json.Unmarshal(raw, &value)
	return value
}
