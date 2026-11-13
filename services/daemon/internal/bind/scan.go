package bind

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// RepoInfo 是一个本机 git 仓库的快照信息，用于绑定页候选列表。
type RepoInfo struct {
	Path           string `json:"path"`
	Branch         string `json:"branch"`
	Dirty          int    `json:"dirty"`
	LastCommitUnix int64  `json:"last_commit_unix"`
}

// DirEntry 是目录浏览器里的一行。
type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsGit bool   `json:"is_git"`
}

// 扫描时跳过的目录名：体积大且不可能直接是仓库根。
var scanPruneNames = map[string]bool{
	"node_modules": true, ".git": true, "vendor": true, "dist": true,
	"build": true, "out": true, "target": true, ".next": true,
	"$Recycle.Bin": true, "System Volume Information": true,
	"AppData": true, "Windows": true, "Program Files": true,
	"Program Files (x86)": true, "ProgramData": true,
}

func hasGitDir(path string) bool {
	info, err := os.Stat(filepath.Join(path, ".git"))
	if err != nil {
		return false
	}
	// .git 可能是目录（普通 clone）或文件（linked worktree 的指针）。
	return info.IsDir() || info.Mode().IsRegular()
}

// InspectRepo 用 git 读取一个仓库的分支、未提交改动数与最近提交时间。
// 任何一步失败都只留空字段，不让单个坏仓库拖垮整个扫描。
func InspectRepo(ctx context.Context, path string) RepoInfo {
	info := RepoInfo{Path: path}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	if out, err := exec.CommandContext(ctx, "git", "-C", path,
		"rev-parse", "--abbrev-ref", "HEAD").Output(); err == nil {
		info.Branch = strings.TrimSpace(string(out))
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", path,
		"log", "-1", "--format=%ct").Output(); err == nil {
		if ts, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
			info.LastCommitUnix = ts
		}
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", path,
		"status", "--porcelain").Output(); err == nil {
		count := 0
		for _, line := range strings.Split(string(out), "\n") {
			if strings.TrimSpace(line) != "" {
				count++
			}
		}
		info.Dirty = count
	}
	return info
}

// ScanRepos 在常见根目录下做有限深度的 git 仓库扫描。
// 深度与耗时都有预算，保证绑定页秒开；扫不到的目录走 Browse 手动找。
func ScanRepos(ctx context.Context, extraRoots []string) []RepoInfo {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	seen := map[string]bool{}
	found := []RepoInfo{}
	const maxResults = 100

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if ctx.Err() != nil || len(found) >= maxResults {
			return
		}
		if seen[dir] {
			return
		}
		seen[dir] = true
		if hasGitDir(dir) {
			found = append(found, InspectRepo(ctx, dir))
			// 仓库内部不再继续深扫，嵌套仓库极少见。
			return
		}
		if depth <= 0 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() || scanPruneNames[entry.Name()] ||
				strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			walk(filepath.Join(dir, entry.Name()), depth-1)
		}
	}

	for _, root := range scanRoots(extraRoots) {
		walk(root, 2)
	}
	sort.Slice(found, func(i, j int) bool {
		return found[i].LastCommitUnix > found[j].LastCommitUnix
	})
	return found
}

// scanRoots 汇总扫描根：用户目录、桌面、文档、存在的盘符根，加上调用方
// 提供的根（例如已绑定仓库的父目录、work-root 的父目录）。
func scanRoots(extra []string) []string {
	roots := []string{}
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			seen[path] = true
			roots = append(roots, path)
		}
	}
	// 调用方提供的根（已绑定仓库的父目录、work-root 的父目录）优先级最高：
	// 扫描有时间预算，先扫最可能有结果的。
	for _, root := range extra {
		add(root)
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(home)
		add(filepath.Join(home, "Desktop"))
		add(filepath.Join(home, "Documents"))
	}
	if runtime.GOOS == "windows" {
		for letter := 'C'; letter <= 'Z'; letter++ {
			add(string(letter) + `:\`)
		}
	} else {
		add("/")
	}
	return roots
}

// Browse 列出一个目录的直接子目录，并标记哪些是 git 仓库。
// 这是绑定页「浏览其他目录」的数据源；结果按名称排序。
func Browse(dir string) ([]DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []DirEntry{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") ||
			scanPruneNames[entry.Name()] {
			continue
		}
		full := filepath.Join(dir, entry.Name())
		out = append(out, DirEntry{
			Name: entry.Name(), Path: full, IsGit: hasGitDir(full),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// IsGitRepo 校验一个路径是不是可用的 git 仓库根。
func IsGitRepo(ctx context.Context, path string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", path,
		"rev-parse", "--is-inside-work-tree").Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}
