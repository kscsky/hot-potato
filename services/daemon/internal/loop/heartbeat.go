package loop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"hotpotato/daemon/internal/redact"
)

// heartbeatWatcher emits heartbeat events for silent adapters. It fires every
// 30 seconds of inactivity (no tool/bash/lifecycle/etc. events) and reports
// process liveness plus recent file activity in the run directory.
type heartbeatWatcher struct {
	dir       string
	events    *eventBatcher
	redactor  *redact.Redactor
	startedAt time.Time

	mu          sync.Mutex
	lastEventAt time.Time
	seenFiles   map[string]int64
}

type fileChange struct {
	path string
	size int64
	op   string
}

func newHeartbeatWatcher(dir string, events *eventBatcher, redactor *redact.Redactor) *heartbeatWatcher {
	now := time.Now()
	w := &heartbeatWatcher{
		dir:         dir,
		events:      events,
		redactor:    redactor,
		startedAt:   now,
		lastEventAt: now,
		seenFiles:   make(map[string]int64),
	}
	// Prime the file map with whatever already exists so we only report deltas.
	w.scanFiles()
	return w
}

func (w *heartbeatWatcher) markEvent() {
	w.mu.Lock()
	w.lastEventAt = time.Now()
	w.mu.Unlock()
}

func (w *heartbeatWatcher) run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.maybeBeat()
		}
	}
}

func (w *heartbeatWatcher) maybeBeat() {
	w.mu.Lock()
	silentFor := time.Since(w.lastEventAt)
	if silentFor < 30*time.Second {
		w.mu.Unlock()
		return
	}
	// Reset the timer so the next beat is 30s after this one, unless a real
	// event arrives in the meantime.
	w.lastEventAt = time.Now()
	w.mu.Unlock()

	elapsed := time.Since(w.startedAt)
	changedFiles := w.scanFiles()

	for _, f := range changedFiles {
		detail := fmt.Sprintf("%s · %s", f.op, humanBytes(f.size))
		w.events.add(structuredClientEvent("file", f.path, w.redactor.Redact(detail), map[string]any{
			"size": f.size,
		}))
	}

	detail := fmt.Sprintf("已运行 %s", formatElapsed(elapsed))
	if len(changedFiles) > 0 {
		detail += " · 最近写入 " + changedFiles[len(changedFiles)-1].path
		if len(changedFiles) > 1 {
			detail += fmt.Sprintf(" · 共 %d 个文件", len(changedFiles))
		}
	} else if recent := w.mostRecentSeen(); recent != "" {
		detail += " · 最近写入 " + recent
	} else {
		detail += " · 工作目录暂无新文件"
	}

	w.events.add(structuredClientEvent("heartbeat", "执行中 · 进程存活", w.redactor.Redact(detail), map[string]any{
		"duration_ms": elapsed.Milliseconds(),
	}))
}

func (w *heartbeatWatcher) scanFiles() []fileChange {
	var list []fileChange
	w.mu.Lock()
	defer w.mu.Unlock()

	_ = filepath.WalkDir(w.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name := filepath.Base(path); name == ".git" || name == "node_modules" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		name := filepath.Base(path)
		if strings.HasPrefix(name, ".") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		size := info.Size()
		rel, _ := filepath.Rel(w.dir, path)
		prev, exists := w.seenFiles[rel]
		w.seenFiles[rel] = size
		if !exists {
			list = append(list, fileChange{path: rel, size: size, op: "新建"})
		} else if prev != size {
			list = append(list, fileChange{path: rel, size: size, op: "更新"})
		}
		return nil
	})

	sort.Slice(list, func(i, j int) bool {
		return list[i].path < list[j].path
	})
	return list
}

func (w *heartbeatWatcher) mostRecentSeen() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	var recent string
	var latest time.Time
	_ = filepath.WalkDir(w.dir, func(path string, d os.DirEntry, err error) error {
		if d.IsDir() {
			if name := filepath.Base(path); name == ".git" || name == "node_modules" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		name := filepath.Base(path)
		if strings.HasPrefix(name, ".") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if recent == "" || info.ModTime().After(latest) {
			rel, _ := filepath.Rel(w.dir, path)
			recent = rel
			latest = info.ModTime()
		}
		return nil
	})
	return recent
}

func formatElapsed(d time.Duration) string {
	seconds := int(d.Seconds())
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	minutes := seconds / 60
	seconds = seconds % 60
	if minutes < 60 {
		if seconds == 0 {
			return fmt.Sprintf("%dm", minutes)
		}
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	hours := minutes / 60
	minutes = minutes % 60
	if minutes == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh %dm", hours, minutes)
}

func humanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}
