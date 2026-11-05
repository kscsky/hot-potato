//go:build windows

package process

import (
	"encoding/csv"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const createNewProcessGroup = 0x00000200

func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
}

// KillTree terminates the process and every descendant. It snapshots the whole
// process table once, so children of an already-exited shim are still found.
func KillTree(pid int) {
	processes, ok := processList()
	if !ok {
		_ = exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
		return
	}

	targets := collectDescendants(processes, pid)
	targets[pid] = true
	_ = exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		current, ok := processList()
		if !ok {
			return
		}
		alive := false
		for target := range targets {
			if _, stillAlive := current[target]; stillAlive {
				alive = true
				killPID(target)
			}
		}
		if !alive {
			// A child can be reparented after the snapshot; sweep its PPID.
			for child, parent := range current {
				if parent == pid && !targets[child] {
					killPID(child)
				}
			}
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func killPID(pid int) {
	_ = exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
}

func collectDescendants(processes map[int]int, pid int) map[int]bool {
	byParent := map[int][]int{}
	for child, parent := range processes {
		byParent[parent] = append(byParent[parent], child)
	}
	seen := map[int]bool{}
	queue := []int{pid}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, child := range byParent[current] {
			if seen[child] {
				continue
			}
			seen[child] = true
			queue = append(queue, child)
		}
	}
	return seen
}

// processList returns child PID -> parent PID for every live process.
func processList() (map[int]int, bool) {
	if processes, ok := wmicProcessList(); ok {
		return processes, true
	}
	return powershellProcessList()
}

func wmicProcessList() (map[int]int, bool) {
	output, err := exec.Command(
		"wmic", "process", "get", "ProcessId,ParentProcessId", "/format:csv",
	).Output()
	if err != nil {
		return nil, false
	}
	return parseProcessCSV(string(output))
}

func powershellProcessList() (map[int]int, bool) {
	output, err := exec.Command(
		"powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance Win32_Process | Select-Object ProcessId,ParentProcessId | ConvertTo-Csv -NoTypeInformation",
	).Output()
	if err != nil {
		return nil, false
	}
	return parseProcessCSV(string(output))
}

func parseProcessCSV(output string) (map[int]int, bool) {
	reader := csv.NewReader(strings.NewReader(strings.TrimSpace(output)))
	rows, err := reader.ReadAll()
	if err != nil || len(rows) == 0 {
		return nil, false
	}
	processes := map[int]int{}
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		child, childErr := strconv.Atoi(strings.TrimSpace(row[len(row)-1]))
		parent, parentErr := strconv.Atoi(strings.TrimSpace(row[len(row)-2]))
		if childErr == nil && parentErr == nil && child > 0 {
			processes[child] = parent
		}
	}
	if len(processes) == 0 {
		return nil, false
	}
	return processes, true
}
