package engine

import (
	"time"
)

const consoleMax = 400

// ConsoleEvent is one row in the live system console.
type ConsoleEvent struct {
	ID     int64          `json:"id"`
	TS     string         `json:"ts"`
	Kind   string         `json:"kind"`  // activity|signal|skip|mlp|backtest|news|lab|promote|system
	Level  string         `json:"level"` // ok|busy|idle|warn|error|info
	Title  string         `json:"title"`
	Detail string         `json:"detail,omitempty"`
	Symbol string         `json:"symbol,omitempty"`
	Meta   map[string]any `json:"meta,omitempty"`
	Count  int            `json:"count"`
}

func (e *Engine) ConsoleSnapshot(limit int) map[string]any {
	if limit <= 0 || limit > consoleMax {
		limit = 200
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(e.console)
	if n == 0 {
		return map[string]any{
			"ok": true, "events": []ConsoleEvent{}, "total": 0,
			"activity": e.activity, "note": "ยังไม่มี event",
		}
	}
	// newest first
	out := make([]ConsoleEvent, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, e.console[i])
	}
	return map[string]any{
		"ok": true, "events": out, "total": n,
		"activity": e.activity, "updated_at": time.Now().Format(time.RFC3339),
	}
}

// LogConsole appends a detailed console row (thread-safe).
func (e *Engine) LogConsole(kind, level, title, detail, symbol string, meta map[string]any) {
	e.mu.Lock()
	e.pushConsoleLocked(kind, level, title, detail, symbol, meta)
	e.mu.Unlock()
}

func (e *Engine) pushConsoleLocked(kind, level, title, detail, symbol string, meta map[string]any) {
	if kind == "" {
		kind = "system"
	}
	if level == "" {
		level = "info"
	}
	if title == "" {
		title = kind
	}
	now := time.Now()
	// Dedupe noisy repeats (eval/idle) within 3s
	if n := len(e.console); n > 0 {
		last := &e.console[n-1]
		if last.Kind == kind && last.Title == title && last.Detail == detail && last.Symbol == symbol {
			if t, err := time.Parse(time.RFC3339, last.TS); err == nil && now.Sub(t) < 3*time.Second {
				last.Count++
				last.TS = now.Format(time.RFC3339)
				return
			}
		}
	}
	e.consoleSeq++
	ev := ConsoleEvent{
		ID: e.consoleSeq, TS: now.Format(time.RFC3339),
		Kind: kind, Level: level, Title: title, Detail: detail,
		Symbol: symbol, Meta: meta, Count: 1,
	}
	e.console = append(e.console, ev)
	if len(e.console) > consoleMax {
		e.console = append([]ConsoleEvent(nil), e.console[len(e.console)-consoleMax:]...)
	}
}

func levelFromLight(light string) string {
	switch light {
	case "ok", "busy", "idle", "warn", "error":
		return light
	case "offline":
		return "error"
	default:
		return "info"
	}
}
