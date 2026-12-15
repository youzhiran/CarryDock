package winutil

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// RunningProcess 描述正在后台运行的与目标软件匹配的进程信息。
type RunningProcess struct {
	PID       uint32
	Name      string
	ExePath   string
	StartTime time.Time
}

// SortRunningProcesses 按进程名称和 PID 稳定排序，便于界面展示与测试断言。
func SortRunningProcesses(procs []RunningProcess) {
	sort.SliceStable(procs, func(i, j int) bool {
		ni := strings.ToLower(procs[i].Name)
		nj := strings.ToLower(procs[j].Name)
		if ni != nj {
			return ni < nj
		}
		return procs[i].PID < procs[j].PID
	})
}

// FormatRunningProcessesSummary 将运行中的进程列表格式化为简洁摘要文本。
func FormatRunningProcessesSummary(procs []RunningProcess, maxItems int) string {
	if len(procs) == 0 {
		return ""
	}
	if maxItems <= 0 {
		maxItems = 3
	}
	limit := min(len(procs), maxItems)
	parts := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		name := strings.TrimSpace(procs[i].Name)
		if name == "" {
			name = fmt.Sprintf("PID %d", procs[i].PID)
		} else {
			name = fmt.Sprintf("%s (PID %d)", name, procs[i].PID)
		}
		parts = append(parts, name)
	}
	summary := strings.Join(parts, ", ")
	if len(procs) > limit {
		summary += fmt.Sprintf(" (+%d)", len(procs)-limit)
	}
	return summary
}
