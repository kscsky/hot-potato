package bind

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// InitGitRepo 在目录里执行 git init 并创建一个空提交，让 worktree 模式可用。
func InitGitRepo(ctx context.Context, dir string) error {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return fmt.Errorf("找不到 git 可执行文件")
	}
	commands := [][]string{
		{"init"},
		{"-c", "user.name=Hot Potato", "-c", "user.email=hotpotato@localhost", "commit", "--allow-empty", "-m", "chore: initialize repository"},
	}
	for _, args := range commands {
		cmd := exec.CommandContext(ctx, gitPath, append([]string{"-C", dir}, args...)...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
		}
	}
	return nil
}
