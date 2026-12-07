package engine

import (
	"fmt"
	"strings"
	"time"

	"smile/brain/internal/ml"
	"smile/brain/internal/store"
)

type ticketManage struct {
	BEDone      bool
	PartialDone bool
	LastTrailSL float64
	LastAction  time.Time
	Exc         Excursion // floating MFE/MAE while open
}

func (e *Engine) manageState(ticket int) *ticketManage {
	if e.managed == nil {
		e.managed = map[int]*ticketManage{}
	}
	st, ok := e.managed[ticket]
	if !ok {
		st = &ticketManage{}
		e.managed[ticket] = st
	}
	return st
}

func floatingBps(p store.Position, bid, ask float64) float64 {
	if p.OpenPrice <= 0 {
		return 0
	}
	side := strings.ToLower(p.Side)
	if side == "buy" {
		px := bid
		if px <= 0 {
			px = ask
		}
		return (px - p.OpenPrice) / p.OpenPrice * 10000
	}
	px := ask
	if px <= 0 {
		px = bid
	}
	return (p.OpenPrice - px) / p.OpenPrice * 10000
}

func midOf(sym store.SymbolTick) (bid, ask, point float64) {
	return sym.Bid, sym.Ask, sym.Point
}

func findSymbol(market store.MarketSnapshot, symbol string) *store.SymbolTick {
	for i := range market.Symbols {
		if market.Symbols[i].Symbol == symbol {
			return &market.Symbols[i]
		}
	}
	return nil
}

func isSmilePos(p store.Position) bool {
	s := strings.ToLower(p.Strategy + " " + p.Comment)
	return strings.Contains(s, "smile") || strings.Contains(s, "jmb|")
}

// manageOpenPositions emits at most one modify/partial per tick (trainable MLP policy).
func (e *Engine) manageOpenPositions(st Settings, market store.MarketSnapshot) *store.Signal {
	if !st.SmileManageEnabled || e.mlp == nil || !e.mlp.Ready(10) {
		return nil
	}
	hour := float64(time.Now().UTC().Hour())
	now := time.Now()

	// Prefer partial, then BE, then trail.
	var bestPartial, bestBE, bestTrail *store.Signal

	for _, p := range market.Positions {
		if p.Ticket <= 0 || !isSmilePos(p) {
			continue
		}
		sym := findSymbol(market, p.Symbol)
		if sym == nil || sym.Bid <= 0 {
			continue
		}
		bid, ask, point := midOf(*sym)
		if point <= 0 {
			point = 0.0001
		}
		bps := floatingBps(p, bid, ask)
		feat := featuresFromTick(*sym, hour)
		ageMin := 0.0
		if p.OpenTime > 0 {
			ageMin = now.Sub(time.Unix(p.OpenTime, 0)).Minutes()
			if ageMin < 0 {
				ageMin = 0
			}
		}
		feat.HoldMin = ageMin
		// Predict without excursion in FeatureVector (entry path stays leak-free).
		_, conf, _, _, params := e.mlp.Predict(feat)
		if conf < st.SmileMLPMinConf*0.80 {
			continue
		}
		ms := e.manageState(p.Ticket)
		if !ms.LastAction.IsZero() && now.Sub(ms.LastAction) < 20*time.Second {
			continue
		}
		// Manage-time context: floating MFE/MAE adjusts BE/trail/partial only.
		applyExcursion(&feat, ms.Exc)
		var excNote string
		params, excNote = ml.AdjustParamsForPath(
			params, ms.Exc.MfeBps, ms.Exc.MaeBps, bps, ageMin, ms.Exc.TMfeMin, ms.Exc.TMaeMin,
		)

		side := strings.ToLower(p.Side)
		curPrice := bid
		if side == "buy" {
			curPrice = bid
		} else {
			curPrice = ask
		}

		excExplain := []string{
			fmt.Sprintf("mfe=%.1f", ms.Exc.MfeBps), fmt.Sprintf("mae=%.1f", ms.Exc.MaeBps),
			fmt.Sprintf("float_bps=%.2f", bps),
		}
		if excNote != "" {
			excExplain = append(excExplain, excNote)
		}

		// Partial take-profit
		if st.SmilePartialEnabled && !ms.PartialDone && bps >= params.PartialBps {
			pct := params.PartialPct
			if pct < 0.2 {
				pct = 0.2
			}
			if pct > 0.8 {
				pct = 0.8
			}
			sig := &store.Signal{
				Action: "partial", Symbol: p.Symbol, Ticket: p.Ticket,
				Strategy: "smile_manage", Confidence: conf, ClosePct: pct,
				Reasons: fmt.Sprintf("mlp partial %.0f%% at +%.1f bps (thr %.1f)%s",
					pct*100, bps, params.PartialBps, manageExcSuffix(excNote)),
				Explain: append([]string{"manage=partial",
					fmt.Sprintf("partial_bps=%.1f", params.PartialBps), fmt.Sprintf("partial_pct=%.2f", pct)}, excExplain...),
				MLFamily: "smile_mlp", MLFeatures: ml.ToMap(feat),
			}
			bestPartial = sig
			continue
		}

		// Move to break-even
		if st.SmileTrailEnabled && !ms.BEDone && bps >= params.BEBps {
			be := p.OpenPrice
			// tiny lock-in beyond BE (~1.5 bps)
			pad := p.OpenPrice * 0.00015
			if side == "buy" {
				be = p.OpenPrice + pad
			} else {
				be = p.OpenPrice - pad
			}
			sig := &store.Signal{
				Action: "modify", Symbol: p.Symbol, Ticket: p.Ticket,
				Strategy: "smile_manage", Confidence: conf, ModifySL: be,
				Reasons: fmt.Sprintf("mlp BE at +%.1f bps (thr %.1f)%s", bps, params.BEBps, manageExcSuffix(excNote)),
				Explain: append([]string{"manage=be", fmt.Sprintf("be_bps=%.1f", params.BEBps)}, excExplain...),
				MLFamily: "smile_mlp", MLFeatures: ml.ToMap(feat),
			}
			bestBE = sig
			continue
		}

		// Trailing stop
		if st.SmileTrailEnabled && bps >= params.TrailActivateBps {
			slPts, _, _ := e.symbolBaselines(p.Symbol, st)
			trailPts := float64(slPts) * params.TrailDistMul
			if trailPts < 40 {
				trailPts = 40
			}
			var newSL float64
			if side == "buy" {
				newSL = curPrice - trailPts*point
				if newSL <= p.OpenPrice && ms.BEDone {
					newSL = p.OpenPrice + p.OpenPrice*0.0001
				}
				if ms.LastTrailSL > 0 && newSL <= ms.LastTrailSL {
					continue
				}
			} else {
				newSL = curPrice + trailPts*point
				if newSL >= p.OpenPrice && ms.BEDone {
					newSL = p.OpenPrice - p.OpenPrice*0.0001
				}
				if ms.LastTrailSL > 0 && newSL >= ms.LastTrailSL {
					continue
				}
			}
			sig := &store.Signal{
				Action: "modify", Symbol: p.Symbol, Ticket: p.Ticket,
				Strategy: "smile_manage", Confidence: conf, ModifySL: newSL,
				Reasons: fmt.Sprintf("mlp trail SL at +%.1f bps dist=%.0fpts%s", bps, trailPts, manageExcSuffix(excNote)),
				Explain: append([]string{"manage=trail",
					fmt.Sprintf("trail_act=%.1f", params.TrailActivateBps), fmt.Sprintf("trail_mul=%.2f", params.TrailDistMul)}, excExplain...),
				MLFamily: "smile_mlp", MLFeatures: ml.ToMap(feat),
			}
			bestTrail = sig
		}
	}

	pick := bestPartial
	if pick == nil {
		pick = bestBE
	}
	if pick == nil {
		pick = bestTrail
	}
	if pick == nil {
		return nil
	}
	ms := e.manageState(pick.Ticket)
	ms.LastAction = now
	if pick.Action == "partial" {
		ms.PartialDone = true
	}
	if pick.Action == "modify" && len(pick.Explain) > 0 && strings.Contains(pick.Explain[0], "be") {
		ms.BEDone = true
	}
	if pick.Action == "modify" && pick.ModifySL > 0 {
		ms.LastTrailSL = pick.ModifySL
	}
	return pick
}

func manageExcSuffix(note string) string {
	if note == "" {
		return ""
	}
	return " · " + note
}

// ManageAdjustSnapshot shows live open-trade excursion + base vs adjusted manage thresholds.
func (e *Engine) ManageAdjustSnapshot() []map[string]any {
	st := e.Settings()
	v := e.mem.View()
	hour := float64(time.Now().UTC().Hour())
	now := time.Now()
	out := make([]map[string]any, 0, 8)
	mlpReady := e.mlp != nil && e.mlp.Ready(10) && st.SmileManageEnabled

	for _, p := range v.Market.Positions {
		if p.Ticket <= 0 || !isSmilePos(p) {
			continue
		}
		sym := findSymbol(v.Market, p.Symbol)
		bps := 0.0
		ageMin := 0.0
		if p.OpenTime > 0 {
			ageMin = now.Sub(time.Unix(p.OpenTime, 0)).Minutes()
			if ageMin < 0 {
				ageMin = 0
			}
		}
		if sym != nil {
			bid, ask, _ := midOf(*sym)
			bps = floatingBps(p, bid, ask)
		}
		ms := e.manageState(p.Ticket)
		row := map[string]any{
			"kind": "mt4", "ticket": p.Ticket, "symbol": p.Symbol, "side": p.Side,
			"float_bps": bps, "age_min": ageMin,
			"mfe_bps": ms.Exc.MfeBps, "mae_bps": ms.Exc.MaeBps,
			"t_mfe_min": ms.Exc.TMfeMin, "t_mae_min": ms.Exc.TMaeMin,
			"be_done": ms.BEDone, "partial_done": ms.PartialDone,
			"mlp_ready": mlpReady, "note": "",
		}
		if mlpReady && sym != nil && sym.Bid > 0 {
			feat := featuresFromTick(*sym, hour)
			feat.HoldMin = ageMin
			_, conf, _, _, base := e.mlp.Predict(feat)
			adj, note := ml.AdjustParamsForPath(
				base, ms.Exc.MfeBps, ms.Exc.MaeBps, bps, ageMin, ms.Exc.TMfeMin, ms.Exc.TMaeMin,
			)
			row["conf"] = conf
			row["note"] = note
			row["be_base"] = base.BEBps
			row["be_adj"] = adj.BEBps
			row["trail_base"] = base.TrailActivateBps
			row["trail_adj"] = adj.TrailActivateBps
			row["partial_base"] = base.PartialBps
			row["partial_adj"] = adj.PartialBps
			row["partial_pct_base"] = base.PartialPct
			row["partial_pct_adj"] = adj.PartialPct
			row["trail_mul_base"] = base.TrailDistMul
			row["trail_mul_adj"] = adj.TrailDistMul
			giveback := 0.0
			if ms.Exc.MfeBps > 1 {
				fav := bps
				if fav < 0 {
					fav = 0
				}
				giveback = (ms.Exc.MfeBps - fav) / ms.Exc.MfeBps
				if giveback < 0 {
					giveback = 0
				}
				if giveback > 1 {
					giveback = 1
				}
			}
			row["giveback"] = giveback
		}
		out = append(out, row)
	}

	e.mu.Lock()
	labs := append([]labPos(nil), e.labOpen...)
	e.mu.Unlock()
	for _, p := range labs {
		sym := findSymbol(v.Market, p.Symbol)
		bps := 0.0
		mid := 0.0
		if sym != nil {
			mid = (sym.Bid + sym.Ask) / 2
			if mid <= 0 {
				mid = sym.Bid
			}
			bps = moveBpsSide(p.Side, p.Entry, mid)
		}
		ageMin := time.Since(p.EntryTS).Minutes()
		if ageMin < 0 {
			ageMin = 0
		}
		row := map[string]any{
			"kind": "lab", "ticket": 0, "id": p.ID, "symbol": p.Symbol, "side": p.Side,
			"float_bps": bps, "age_min": ageMin,
			"mfe_bps": p.Exc.MfeBps, "mae_bps": p.Exc.MaeBps,
			"t_mfe_min": p.Exc.TMfeMin, "t_mae_min": p.Exc.TMaeMin,
			"be_done": false, "partial_done": false,
			"mlp_ready": mlpReady, "note": "", "explore": p.Explore,
		}
		if mlpReady && sym != nil && sym.Bid > 0 {
			feat := featuresFromTick(*sym, hour)
			feat.HoldMin = ageMin
			_, conf, _, _, base := e.mlp.Predict(feat)
			adj, note := ml.AdjustParamsForPath(
				base, p.Exc.MfeBps, p.Exc.MaeBps, bps, ageMin, p.Exc.TMfeMin, p.Exc.TMaeMin,
			)
			row["conf"] = conf
			row["note"] = note
			row["be_base"] = base.BEBps
			row["be_adj"] = adj.BEBps
			row["trail_base"] = base.TrailActivateBps
			row["trail_adj"] = adj.TrailActivateBps
			row["partial_base"] = base.PartialBps
			row["partial_adj"] = adj.PartialBps
			row["partial_pct_base"] = base.PartialPct
			row["partial_pct_adj"] = adj.PartialPct
			giveback := 0.0
			if p.Exc.MfeBps > 1 {
				fav := bps
				if fav < 0 {
					fav = 0
				}
				giveback = (p.Exc.MfeBps - fav) / p.Exc.MfeBps
				if giveback < 0 {
					giveback = 0
				}
				if giveback > 1 {
					giveback = 1
				}
			}
			row["giveback"] = giveback
		}
		out = append(out, row)
	}
	return out
}

func (e *Engine) pruneManaged(market store.MarketSnapshot) {
	if e.managed == nil {
		return
	}
	live := map[int]struct{}{}
	for _, p := range market.Positions {
		live[p.Ticket] = struct{}{}
	}
	for t := range e.managed {
		if _, ok := live[t]; !ok {
			delete(e.managed, t)
		}
	}
}
