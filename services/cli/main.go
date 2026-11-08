package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

var Version = "0.4.0-dev"

type App struct {
	ctx           context.Context
	stdout        io.Writer
	stderr        io.Writer
	stdin         io.Reader
	json          bool
	serverFlag    string
	tokenFlag     string
	workspaceFlag string
	configFlag    string
	configPath    string
	config        Config
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Stdin))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, stdin io.Reader) int {
	app := &App{ctx: ctx, stdout: stdout, stderr: stderr, stdin: stdin}
	global := flag.NewFlagSet("hotpotato", flag.ContinueOnError)
	global.SetOutput(stderr)
	global.StringVar(&app.serverFlag, "server", "", "API 地址（默认 HP_SERVER_URL 或配置）")
	global.StringVar(&app.tokenFlag, "token", "", "PAT（默认 HP_TOKEN 或配置）")
	global.StringVar(&app.workspaceFlag, "workspace", "", "工作区 slug（默认 HP_WORKSPACE 或配置）")
	global.StringVar(&app.configFlag, "config", "", "配置文件路径")
	global.BoolVar(&app.json, "json", false, "输出 JSON")
	version := global.Bool("version", false, "打印版本")
	if err := global.Parse(args); err != nil {
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, Version)
		return 0
	}
	rest := global.Args()
	if len(rest) == 0 {
		usage(stdout)
		return 0
	}
	path, err := configPath(app.configFlag)
	if err != nil {
		fmt.Fprintln(stderr, "配置路径无效:", err)
		return 1
	}
	app.configPath = path
	app.config, err = loadConfig(path)
	if err != nil {
		fmt.Fprintln(stderr, "读取配置失败:", err)
		return 1
	}
	command, commandArgs := rest[0], rest[1:]
	switch command {
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "version":
		fmt.Fprintln(stdout, Version)
		return 0
	case "login":
		err = app.login(commandArgs)
	case "logout":
		err = app.logout()
	case "whoami":
		err = app.whoami()
	case "workspace":
		err = app.workspace(commandArgs)
	case "inbox":
		err = app.inbox()
	case "issues":
		err = app.issue(append([]string{"list"}, commandArgs...))
	case "issue":
		err = app.issue(commandArgs)
	case "turn":
		err = app.turn(commandArgs)
	case "logs":
		err = app.logs(commandArgs)
	case "chat":
		err = app.chat(commandArgs)
	case "run":
		err = app.run(commandArgs)
	default:
		fmt.Fprintf(stderr, "未知命令 %q\n", command)
		usage(stderr)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "错误:", err)
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprint(w, `hp — Hot Potato CLI

用法:
  hp [全局参数] <命令> [参数]

全局参数:
  --server <url>       API 地址
  --token <pat>        个人访问令牌（也可用 HP_TOKEN）
  --workspace <slug>   默认工作区
  --json               输出 JSON
  --config <path>      配置文件路径
  --version

命令:
  login                设备码登录并保存 token
  logout               清除本地 token
  whoami               当前账号与工作区
  workspace list       列出工作区
  workspace use <slug> 设置默认工作区
  inbox                查看我的回合
  issues               任务列表（等价 issue list）
  issue list           任务列表
  issue show <id>      任务详情（等价 issue view）
  issue new            创建任务或按模板派发（等价 issue create）
  issue comment --body <text> <id>   发表评论
  issue pass --summary <text> <id>   交棒当前回合
  issue approve <id>                 批准当前交接
  issue watch <id>                   实时关注任务事件
  turn approve <id>    批准当前交接
  logs <issue-id>      跟随该任务最近一次运行日志
  chat                 会话与消息
  run logs --follow <run-id>         查看运行日志
`)
}
