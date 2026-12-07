package engine

import (
	"strings"
	"time"

	"smile/brain/internal/store"
)

// NoteManualClose records a discretionary close from dashboard/API so live-learn
// can tag the resulting episode as live_manual even if EA exit_reason is blank.
func (e *Engine) NoteManualClose(sig store.Signal) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	if e.manualTickets == nil {
		e.manualTickets = map[int]time.Time{}
	}
	action := strings.ToLower(sig.Action)
	if action == "flatten" || action == "close" && sig.Ticket <= 0 {
		e.manualFlatten = now
	}
	if sig.Ticket > 0 {
		e.manualTickets[sig.Ticket] = now
	}
	detail := sig.Reasons
	if detail == "" {
		detail = action
	}
	sym := sig.Symbol
	meta := map[string]any{"action": action, "strategy": sig.Strategy}
	if sig.Ticket > 0 {
		meta["ticket"] = sig.Ticket
	}
	e.pushConsoleLocked("signal", "warn", "manual_close "+action, detail, sym, meta)
}

func (e *Engine) consumeManualClose(ticket int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	if t, ok := e.manualTickets[ticket]; ok {
		delete(e.manualTickets, ticket)
		return now.Sub(t) < 30*time.Minute
	}
	if !e.manualFlatten.IsZero() && now.Sub(e.manualFlatten) < 5*time.Minute {
		return true
	}
	return false
}

func classifyExitReason(tr store.TradeResult, manualHint bool) string {
	r := strings.ToLower(strings.TrimSpace(tr.ExitReason))
	if r != "" && r != "unknown" {
		return r
	}
	st := strings.ToLower(tr.Strategy)
	cmt := strings.ToLower(tr.Comment)
	reasons := st + " " + cmt
	switch {
	case strings.Contains(reasons, "manual_close"), strings.Contains(reasons, "dashboard"):
		return "manual"
	case strings.Contains(reasons, "smile_manage"), strings.Contains(reasons, "partial"),
		strings.Contains(reasons, "trail"), strings.Contains(reasons, "break_even"):
		return "manage"
	case strings.Contains(reasons, "time_stop"):
		return "time_stop"
	case strings.Contains(reasons, "flatten"):
		return "flatten"
	case manualHint:
		return "manual"
	default:
		// No TP/SL/manage tag from EA — treat as discretionary human close.
		return "manual"
	}
}

func episodeSourceForExit(exit string, win bool, holdMin float64) string {
	base := "live_win"
	if !win {
		base = "live_loss"
		if holdMin > 0 && holdMin < 5 {
			base = "live_loss_short"
		}
	}
	switch exit {
	case "manual", "flatten":
		if win {
			return "live_manual_win"
		}
		return "live_manual_loss"
	case "manage":
		if win {
			return "live_manage_win"
		}
		return "live_manage_loss"
	case "time_stop":
		if win {
			return "live_time_win"
		}
		return "live_time_loss"
	case "tp":
		return "live_tp"
	case "sl":
		return "live_sl"
	default:
		return base
	}
}
