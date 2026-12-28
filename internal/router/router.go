package router

import (
	"strings"
)

// Decision records the resolved model and turn metadata for telemetry and trace display.
type Decision struct {
	Model     string
	TierLabel string
	Reason    string
}

// ClassifyIntent detects high-leverage engineering task categories (layout, optimize, debug)
// so Kodo can inject prefix-safe verification protocols at turn level.
func ClassifyIntent(prompt string) string {
	l := strings.ToLower(prompt)
	layoutKWs := []string{"layout", "css", "ui ", "design", "responsive", "align", "overlap", "pixel", "frontend", "界面", "布局", "排版", "样式", "对齐"}
	for _, kw := range layoutKWs {
		if strings.Contains(l, kw) {
			return "layout"
		}
	}
	optKWs := []string{"optimiz", "benchmark", "perf", "latency", "faster", "speed up", "memory", "alloc", "throughput", "优化", "性能", "压测", "耗时", "提速"}
	for _, kw := range optKWs {
		if strings.Contains(l, kw) {
			return "optimize"
		}
	}
	debugKWs := []string{"debug", "bug", "crash", "panic", "fail", "failing", "broken", "fix ", "error", "race", "deadlock", "排查", "报错", "修复", "崩溃", "死锁"}
	for _, kw := range debugKWs {
		if strings.Contains(l, kw) {
			return "debug"
		}
	}
	return "general"
}

// ProtocolBrief returns a concise, prefix-safe execution protocol appended to user turns
// (never mutating the frozen system prompt at index 0, keeping KV prefix cache continuity intact).
func ProtocolBrief(intent string) string {
	switch intent {
	case "debug":
		return "[Kodo Debug Protocol] 1) Reproduce the failure with a real command/test first. 2) Isolate root cause with targeted reads. 3) Apply minimal fix and re-run verification until exit 0. Never stop on unverified guesses."
	case "optimize":
		return "[Kodo Optimization Protocol] 1) Run a measurable baseline benchmark first and record exact numbers. 2) Apply structural optimization. 3) Re-run the exact same benchmark and report Before vs After delta. Iterate if gain is trivial."
	case "layout":
		return "[Kodo Visual Layout Protocol] After editing UI/HTML/CSS, open the page with browser_open and call browser_screenshot to visually inspect alignment, spacing, contrast, and zero overlap before finishing."
	default:
		return ""
	}
}
