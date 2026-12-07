package engine

import (
	"strings"
	"time"

	"smile/brain/internal/ml"
	"smile/brain/internal/store"
)

// Excursion tracks floating max favorable / adverse excursion while a trade is open.
type Excursion struct {
	MfeBps  float64
	MaeBps  float64
	TMfeMin float64
	TMaeMin float64
}

func moveBpsSide(side string, entry, px float64) float64 {
	if entry <= 0 || px <= 0 {
		return 0
	}
	if strings.ToLower(side) == "buy" {
		return (px - entry) / entry * 10000
	}
	return (entry - px) / entry * 10000
}

// UpdateExcursion mutates e with the latest floating bps sample.
func UpdateExcursion(e *Excursion, bps, holdMin float64) {
	if e == nil {
		return
	}
	if bps > e.MfeBps {
		e.MfeBps = bps
		e.TMfeMin = holdMin
	}
	adv := -bps
	if adv > e.MaeBps {
		e.MaeBps = adv
		e.TMaeMin = holdMin
	}
}

func applyExcursion(feat *ml.Features, ex Excursion) {
	if feat == nil {
		return
	}
	feat.MfeBps = ex.MfeBps
	feat.MaeBps = ex.MaeBps
	feat.TMfeMin = ex.TMfeMin
	feat.TMaeMin = ex.TMaeMin
}

func (e *Engine) trackLiveExcursions(market store.MarketSnapshot) {
	now := time.Now()
	for _, p := range market.Positions {
		if p.Ticket <= 0 || !isSmilePos(p) || p.OpenPrice <= 0 {
			continue
		}
		sym := findSymbol(market, p.Symbol)
		if sym == nil {
			continue
		}
		bid, ask, _ := midOf(*sym)
		bps := floatingBps(p, bid, ask)
		ageMin := 0.0
		if p.OpenTime > 0 {
			ageMin = now.Sub(time.Unix(p.OpenTime, 0)).Minutes()
			if ageMin < 0 {
				ageMin = 0
			}
		}
		ms := e.manageState(p.Ticket)
		UpdateExcursion(&ms.Exc, bps, ageMin)
	}
}

func (e *Engine) takeTicketExcursion(ticket int) Excursion {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.managed == nil {
		return Excursion{}
	}
	ms, ok := e.managed[ticket]
	if !ok || ms == nil {
		return Excursion{}
	}
	return ms.Exc
}

func (e *Engine) decoratePositions(positions []store.Position) []map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]map[string]any, 0, len(positions))
	for _, p := range positions {
		row := map[string]any{
			"ticket": p.Ticket, "symbol": p.Symbol, "side": p.Side, "lots": p.Lots,
			"open_price": p.OpenPrice, "profit": p.Profit, "open_time": p.OpenTime,
			"strategy": p.Strategy, "comment": p.Comment,
			"mfe_bps": 0.0, "mae_bps": 0.0, "t_mfe_min": 0.0, "t_mae_min": 0.0,
		}
		if e.managed != nil {
			if ms, ok := e.managed[p.Ticket]; ok && ms != nil {
				row["mfe_bps"] = ms.Exc.MfeBps
				row["mae_bps"] = ms.Exc.MaeBps
				row["t_mfe_min"] = ms.Exc.TMfeMin
				row["t_mae_min"] = ms.Exc.TMaeMin
			}
		}
		out = append(out, row)
	}
	return out
}
