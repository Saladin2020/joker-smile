package engine

import (
	"math"

	"smile/brain/internal/db"
)

type ChartSeries struct {
	Symbol string    `json:"symbol"`
	Labels []string  `json:"labels"`
	Closes []float64 `json:"closes"`
}

type NamedSeries struct {
	Labels []string  `json:"labels"`
	Values []float64 `json:"values"`
	Note   string    `json:"note,omitempty"`
}

type LiveEquityChart struct {
	Labels         []string  `json:"labels"`
	Equity         []float64 `json:"equity"`
	Balance        []float64 `json:"balance"`
	Delta          []float64 `json:"delta"`
	CurrentEquity  float64   `json:"current_equity"`
	CurrentBalance float64   `json:"current_balance"`
	CurrentDelta   float64   `json:"current_delta"`
	Note           string    `json:"note,omitempty"`
}

type ChartsPayload struct {
	OK           bool                  `json:"ok"`
	Note         string                `json:"note,omitempty"`
	Prices       []ChartSeries         `json:"prices"`
	Equity       []float64             `json:"equity_curve"`
	EquityPeak   []float64             `json:"equity_peak,omitempty"`
	Drawdown     []float64             `json:"drawdown"`
	DailyPnL     NamedSeries           `json:"daily_pnl"`
	StrategyPnL  NamedSeries           `json:"strategy_pnl"`
	SymbolPnL    NamedSeries           `json:"symbol_pnl"` // labels=symbols ranked best→worst
	SymbolRank   []db.SymbolStat       `json:"symbol_rank"`
	HoldStats         db.HoldStats          `json:"hold_stats"`
	HoldBuckets       NamedSeries           `json:"hold_buckets"`
	HoldScatter       []db.HoldScatterPoint `json:"hold_scatter"`
	ExcursionScatter  []db.ExcursionPoint   `json:"excursion_scatter"`
	ExcursionStats    db.ExcursionStats     `json:"excursion_stats"`
	LiveEquity        LiveEquityChart       `json:"live_equity"`
	HistoryBars       int                   `json:"history_bars"`
}

func (e *Engine) ChartsOverview() ChartsPayload {
	// Charts are live-trade only (smile_live). No explore/paper/test/lab fills.
	out := ChartsPayload{OK: true, Note: "live_trades_only", HistoryBars: 0}
	v := e.mem.View()

	if e.database != nil {
		eq := e.database.EquityCurve(800)
		out.Equity = eq
		peak := make([]float64, len(eq))
		dd := make([]float64, len(eq))
		hw := 0.0
		for i, v := range eq {
			if i == 0 || v > hw {
				hw = v
			}
			peak[i] = hw
			if hw > 0 {
				dd[i] = (hw - v) / math.Max(1, math.Abs(hw)) * 100
			} else if v < 0 {
				dd[i] = math.Abs(v)
			}
		}
		out.EquityPeak = peak
		out.Drawdown = dd

		dl, dv := e.database.DailyPnL(45)
		out.DailyPnL = NamedSeries{Labels: dl, Values: dv}
		sl, sv := e.database.StrategyPnL()
		out.StrategyPnL = NamedSeries{Labels: sl, Values: sv}
		rank := e.database.SymbolPnLRank()
		out.SymbolRank = rank
		symL, symV := make([]string, 0, len(rank)), make([]float64, 0, len(rank))
		for _, r := range rank {
			symL = append(symL, r.Symbol)
			symV = append(symV, r.Profit)
		}
		out.SymbolPnL = NamedSeries{Labels: symL, Values: symV, Note: "เรียงกำไรสูง→ขาดทุนสูง"}
		out.HoldStats = e.database.HoldDurationStats()
		hbL, hbV := e.database.HoldBucketSeries()
		out.HoldBuckets = NamedSeries{Labels: hbL, Values: hbV, Note: "ความถี่ระยะถือ"}
		out.HoldScatter = e.database.HoldScatter(300)
		out.ExcursionScatter = e.database.ExcursionScatter(400)
		out.ExcursionStats = e.database.ExcursionStatsFromPoints(out.ExcursionScatter)
		if out.ExcursionStats.WithExcursion == 0 {
			out.ExcursionStats = e.database.ExcursionStatsFromHold(out.HoldScatter)
		}

		labs, eqL, balL, dlt := e.database.LiveEquitySeries(400)
		out.LiveEquity = LiveEquityChart{
			Labels: labs, Equity: eqL, Balance: balL, Delta: dlt,
			CurrentEquity: v.Market.Equity, CurrentBalance: v.Market.Balance,
			CurrentDelta: v.Market.Equity - v.Market.Balance,
		}
		if len(labs) == 0 {
			out.LiveEquity.Note = "รอ equity snapshots จาก Brain"
		}
	} else {
		out.Note = "db unavailable"
	}
	return out
}

func (e *Engine) CalendarBundle(year, month int) map[string]any {
	if e.database == nil {
		return map[string]any{"ok": false, "note": "db unavailable"}
	}
	cal := e.database.ProfitCalendar(year, month)
	v := e.mem.View()
	openPL := 0.0
	for _, p := range v.Market.Positions {
		openPL += p.Profit
	}
	cal["open_result"] = openPL
	cal["open_trades"] = v.Market.OpenTrades
	cal["equity"] = v.Market.Equity
	cal["balance"] = v.Market.Balance
	return cal
}
