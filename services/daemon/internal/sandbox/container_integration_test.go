//go:build containerintegration

package sandbox

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Run with:
//
//	HP_SANDBOX_TEST_IMAGE=<image with sh> go test -tags containerintegration ./internal/sandbox
func TestContainerLauncherIntegration(t *testing.T) {
	image := strings.TrimSpace(os.Getenv("HP_SANDBOX_TEST_IMAGE"))
	if image == "" {
		t.Skip("HP_SANDBOX_TEST_IMAGE is not set")
	}
	launcher := New(Settings{
		Image: image, Network: "none", InstanceID: "test-instance",
		ContainerCLI: "sh",
	})
	if err := launcher.Validate(context.Background()); err != nil {
		t.Fatal(err)
	}

	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "probe.txt"), []byte("mounted"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd, err := launcher.Command("run-container-test", "ws-test", workDir,
		launcher.Settings.Runtime,
		[]string{"-c", "cat /workspace/probe.txt && test ! -e /root/.ssh && test -z \"$HP_RUNTIME_TOKEN\" && test -z \"$HP_DATABASE_URL\" && echo ok"})
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("container run failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "mounted") || !strings.Contains(string(output), "ok") {
		t.Fatalf("output = %s", output)
	}
	if err := launcher.Cleanup(context.Background(), "run-container-test"); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.Command(launcher.Settings.Runtime, "inspect", ContainerName("run-container-test")).CombinedOutput(); err == nil {
		t.Fatal("container still exists after cleanup")
	}

	slow, err := launcher.Command("run-cancel-test", "ws-test", workDir,
		launcher.Settings.Runtime, []string{"-c", "sleep 60"})
	if err != nil {
		t.Fatal(err)
	}
	if err := slow.Start(); err != nil {
		t.Fatal(err)
	}
	if err := launcher.Cleanup(context.Background(), "run-cancel-test"); err != nil {
		t.Fatal(err)
	}
	_ = slow.Wait()
	if _, err := exec.Command(launcher.Settings.Runtime, "inspect", ContainerName("run-cancel-test")).CombinedOutput(); err == nil {
		t.Fatal("cancelled container still exists")
	}
}
