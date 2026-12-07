package db

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func parseTradeTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339, "2006.01.02 15:04:05", "2006-01-02 15:04:05",
		"2006.01.02 15:04", "2006-01-02 15:04",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

func dayKey(s string) string {
	t := parseTradeTime(s)
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

// isLiveTrade keeps only real smile_live fills (excludes explore / paper / test / lab).
func isLiveTrade(strategy, comment string) bool {
	s := strings.ToLower(strings.TrimSpace(strategy))
	c := strings.ToLower(strings.TrimSpace(comment))
	blob := s + " " + c
	if strings.Contains(blob, "explore") || strings.Contains(blob, "test_trade") ||
		strings.Contains(blob, "paper") || strings.Contains(blob, "smile_lab") {
		return false
	}
	if strings.HasPrefix(s, "smile_live") || strings.Contains(c, "|smile_live|") || strings.Contains(c, "smile_live") {
		return true
	}
	return false
}

// liveTradeWhere is SQL for closed real live trades only.
const liveTradeWhere = `close_time != '' AND (
  lower(COALESCE(strategy,'')) LIKE 'smile_live%'
  OR lower(COALESCE(comment,'')) LIKE '%smile_live%'
) AND lower(COALESCE(strategy,'')) NOT LIKE '%explore%'
AND lower(COALESCE(strategy,'')) NOT LIKE '%test%'
AND lower(COALESCE(strategy,'')) NOT LIKE '%paper%'`

// ProfitCalendar aggregates closed P/L by day for a calendar month (real live trades only).
func (d *DB) ProfitCalendar(year, month int) map[string]any {
	if year < 2000 || month < 1 || month > 12 {
		now := time.Now()
		year, month = now.Year(), int(now.Month())
	}
	rows, err := d.sql.Query(`SELECT ticket, close_time, profit, COALESCE(strategy,''), COALESCE(comment,'') FROM trades WHERE ` + liveTradeWhere)
	if err != nil {
		return map[string]any{"ok": false, "note": err.Error()}
	}
	defer rows.Close()

	type dayAgg struct {
		profit float64
		trades int
	}
	byDay := map[int]*dayAgg{}
	seenTicket := map[int]bool{}
	monthProfit := 0.0
	monthTrades := 0
	profitDays := 0
	best, worst := 0.0, 0.0
	bestSet, worstSet := false, false

	for rows.Next() {
		var ticket int
		var ct, strat, comment string
		var p float64
		if rows.Scan(&ticket, &ct, &p, &strat, &comment) != nil {
			continue
		}
		if !isLiveTrade(strat, comment) {
			continue
		}
		if ticket > 0 {
			if seenTicket[ticket] {
				continue
			}
			seenTicket[ticket] = true
		}
		t := parseTradeTime(ct)
		if t.IsZero() || t.Year() != year || int(t.Month()) != month {
			continue
		}
		day := t.Day()
		a := byDay[day]
		if a == nil {
			a = &dayAgg{}
			byDay[day] = a
		}
		a.profit += p
		a.trades++
		monthProfit += p
		monthTrades++
	}
	for _, a := range byDay {
		if a.profit > 0 {
			profitDays++
		}
		if !bestSet || a.profit > best {
			best, bestSet = a.profit, true
		}
		if !worstSet || a.profit < worst {
			worst, worstSet = a.profit, true
		}
	}

	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	lastDay := first.AddDate(0, 1, -1).Day()
	startPad := (int(first.Weekday()) + 6) % 7
	today := time.Now()
	isThisMonth := today.Year() == year && int(today.Month()) == month

	cells := []map[string]any{}
	weeks := []map[string]any{}
	weekProfit, weekTrades, weekActive := 0.0, 0, 0
	flushWeek := func() {
		weeks = append(weeks, map[string]any{
			"profit": weekProfit, "trades": weekTrades, "active_days": weekActive,
		})
		weekProfit, weekTrades, weekActive = 0, 0, 0
	}

	col := 0
	for i := 0; i < startPad; i++ {
		cells = append(cells, map[string]any{"empty": true})
		col++
	}
	for day := 1; day <= lastDay; day++ {
		a := byDay[day]
		profit, trades := 0.0, 0
		if a != nil {
			profit, trades = a.profit, a.trades
			weekProfit += profit
			weekTrades += trades
			if trades > 0 {
				weekActive++
			}
		}
		cells = append(cells, map[string]any{
			"day": day, "profit": profit, "trades": trades,
			"date":  fmt.Sprintf("%04d-%02d-%02d", year, month, day),
			"today": isThisMonth && today.Day() == day,
		})
		col++
		if col == 7 {
			flushWeek()
			col = 0
		}
	}
	if col > 0 {
		for col < 7 {
			cells = append(cells, map[string]any{"empty": true})
			col++
		}
		flushWeek()
	}

	todayProfit, todayTrades := 0.0, 0
	if isThisMonth {
		if a := byDay[today.Day()]; a != nil {
			todayProfit, todayTrades = a.profit, a.trades
		}
	}
	monthNames := []string{
		"", "มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน",
		"กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม",
	}
	return map[string]any{
		"ok": true, "year": year, "month": month,
		"label":    fmt.Sprintf("%s %d", monthNames[month], year),
		"label_en": first.Format("January 2006"),
		"cells": cells, "weeks": weeks,
		"month_profit": monthProfit, "month_trades": monthTrades,
		"profit_days": profitDays, "active_days": len(byDay),
		"best_day": best, "worst_day": worst,
		"today_profit": todayProfit, "today_trades": todayTrades,
		"weekday_headers": []string{"จ", "อ", "พ", "พฤ", "ศ", "ส", "อา"},
		"scope_th":        "นับเฉพาะเทรดจริง smile_live · ไม่รวม explore/paper/test · 1 ticket = 1 ไม้",
		"live_only":       true,
	}
}

func (d *DB) LiveEquitySeries(limit int) (labels []string, equity, balance, delta []float64) {
	if limit <= 0 {
		limit = 400
	}
	rows, err := d.sql.Query(`SELECT ts, equity, balance FROM equity_snapshots ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, nil, nil, nil
	}
	defer rows.Close()
	type row struct {
		ts      string
		eq, bal float64
	}
	tmp := []row{}
	for rows.Next() {
		var r row
		if rows.Scan(&r.ts, &r.eq, &r.bal) != nil {
			continue
		}
		tmp = append(tmp, r)
	}
	for i, j := 0, len(tmp)-1; i < j; i, j = i+1, j-1 {
		tmp[i], tmp[j] = tmp[j], tmp[i]
	}
	for _, r := range tmp {
		lab := r.ts
		if t := parseTradeTime(r.ts); !t.IsZero() {
			lab = t.Format("01-02 15:04")
		} else if len(r.ts) >= 16 {
			lab = strings.ReplaceAll(r.ts[5:16], "T", " ")
		}
		labels = append(labels, lab)
		equity = append(equity, r.eq)
		balance = append(balance, r.bal)
		delta = append(delta, r.eq-r.bal)
	}
	return
}

func (d *DB) EquityCurve(limit int) []float64 {
	if limit <= 0 {
		limit = 500
	}
	rows, err := d.sql.Query(`SELECT profit, COALESCE(strategy,''), COALESCE(comment,'') FROM trades WHERE `+liveTradeWhere+` ORDER BY id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	eq := []float64{0}
	sum := 0.0
	n := 0
	for rows.Next() {
		var p float64
		var strat, comment string
		if rows.Scan(&p, &strat, &comment) != nil {
			continue
		}
		if !isLiveTrade(strat, comment) {
			continue
		}
		sum += p
		eq = append(eq, sum)
		n++
		if limit > 0 && n >= limit {
			break
		}
	}
	return eq
}

func (d *DB) DailyPnL(maxDays int) (labels []string, values []float64) {
	if maxDays <= 0 {
		maxDays = 45
	}
	rows, err := d.sql.Query(`SELECT close_time, profit, COALESCE(strategy,''), COALESCE(comment,'') FROM trades WHERE ` + liveTradeWhere + ` ORDER BY id ASC`)
	if err != nil {
		return nil, nil
	}
	defer rows.Close()
	order := []string{}
	agg := map[string]float64{}
	for rows.Next() {
		var ct, strat, comment string
		var p float64
		if rows.Scan(&ct, &p, &strat, &comment) != nil {
			continue
		}
		if !isLiveTrade(strat, comment) {
			continue
		}
		day := dayKey(ct)
		if day == "" {
			continue
		}
		if _, ok := agg[day]; !ok {
			order = append(order, day)
		}
		agg[day] += p
	}
	if len(order) > maxDays {
		order = order[len(order)-maxDays:]
	}
	for _, dkey := range order {
		labels = append(labels, dkey[5:]) // MM-DD
		values = append(values, agg[dkey])
	}
	return
}

func (d *DB) StrategyPnL() (labels []string, values []float64) {
	rows, err := d.sql.Query(`SELECT COALESCE(strategy,''), COALESCE(comment,''), profit FROM trades WHERE ` + liveTradeWhere)
	if err != nil {
		return nil, nil
	}
	defer rows.Close()
	agg := map[string]float64{}
	order := []string{}
	for rows.Next() {
		var s, c string
		var p float64
		if rows.Scan(&s, &c, &p) != nil {
			continue
		}
		if !isLiveTrade(s, c) {
			continue
		}
		if s == "" {
			s = "smile_live"
		}
		if _, ok := agg[s]; !ok {
			order = append(order, s)
		}
		agg[s] += p
	}
	for i := 0; i < len(order); i++ {
		for j := i + 1; j < len(order); j++ {
			if agg[order[j]] > agg[order[i]] {
				order[i], order[j] = order[j], order[i]
			}
		}
	}
	for _, s := range order {
		labels = append(labels, s)
		values = append(values, agg[s])
	}
	return
}

// SymbolStat ranks pairs by total closed P/L (best → worst).
type SymbolStat struct {
	Symbol     string  `json:"symbol"`
	Profit     float64 `json:"profit"`
	Trades     int     `json:"trades"`
	Wins       int     `json:"wins"`
	Hit        float64 `json:"hit"`
	AvgHoldMin float64 `json:"avg_hold_min"`
	BestTrade  float64 `json:"best_trade"`
	WorstTrade float64 `json:"worst_trade"`
}

func (d *DB) SymbolPnLRank() []SymbolStat {
	rows, err := d.sql.Query(`SELECT ticket, symbol, profit, open_time, close_time, COALESCE(strategy,''), COALESCE(comment,'')
FROM trades WHERE ` + liveTradeWhere + ` ORDER BY id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	type agg struct {
		profit, holdSum, best, worst float64
		n, wins                      int
		bestSet, worstSet            bool
	}
	by := map[string]*agg{}
	seen := map[int]bool{}
	order := []string{}
	for rows.Next() {
		var ticket int
		var sym, ot, ct, strat, comment string
		var p float64
		if rows.Scan(&ticket, &sym, &p, &ot, &ct, &strat, &comment) != nil {
			continue
		}
		if !isLiveTrade(strat, comment) {
			continue
		}
		if ticket > 0 {
			if seen[ticket] {
				continue
			}
			seen[ticket] = true
		}
		if sym == "" {
			sym = "?"
		}
		a := by[sym]
		if a == nil {
			a = &agg{}
			by[sym] = a
			order = append(order, sym)
		}
		a.n++
		a.profit += p
		if p > 0 {
			a.wins++
		}
		if !a.bestSet || p > a.best {
			a.best, a.bestSet = p, true
		}
		if !a.worstSet || p < a.worst {
			a.worst, a.worstSet = p, true
		}
		o, c := parseTradeTime(ot), parseTradeTime(ct)
		if !o.IsZero() && !c.IsZero() {
			h := c.Sub(o).Minutes()
			if h > 0 {
				a.holdSum += h
			}
		}
	}
	out := make([]SymbolStat, 0, len(by))
	for _, sym := range order {
		a := by[sym]
		hit := 0.0
		avgHold := 0.0
		if a.n > 0 {
			hit = float64(a.wins) / float64(a.n)
			avgHold = a.holdSum / float64(a.n)
		}
		out = append(out, SymbolStat{
			Symbol: sym, Profit: a.profit, Trades: a.n, Wins: a.wins, Hit: hit,
			AvgHoldMin: avgHold, BestTrade: a.best, WorstTrade: a.worst,
		})
	}
	// sort profit desc
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Profit > out[i].Profit {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// HoldStats summarizes hold durations for wins/losses.
type HoldStats struct {
	N                 int     `json:"n"`
	AvgHoldMin        float64 `json:"avg_hold_min"`
	MedianHoldMin     float64 `json:"median_hold_min"`
	LongestHoldMin    float64 `json:"longest_hold_min"`
	ShortestHoldMin   float64 `json:"shortest_hold_min"`
	BestWinHoldMin    float64 `json:"best_win_hold_min"`    // hold of largest winning trade
	BestWinProfit     float64 `json:"best_win_profit"`
	WorstLossHoldMin  float64 `json:"worst_loss_hold_min"`  // hold of largest losing trade
	WorstLossProfit   float64 `json:"worst_loss_profit"`
	AvgWinHoldMin     float64 `json:"avg_win_hold_min"`
	AvgLossHoldMin    float64 `json:"avg_loss_hold_min"`
	MostCommonBucket  string  `json:"most_common_bucket"` // e.g. "15-30m"
	MostCommonCount   int     `json:"most_common_count"`
	FastExitCount     int     `json:"fast_exit_count"` // hold < 5m
	FastExitPnL       float64 `json:"fast_exit_pnl"`
}

func holdBucket(min float64) string {
	switch {
	case min < 5:
		return "0-5m"
	case min < 15:
		return "5-15m"
	case min < 30:
		return "15-30m"
	case min < 60:
		return "30-60m"
	case min < 120:
		return "1-2h"
	case min < 240:
		return "2-4h"
	default:
		return "4h+"
	}
}

func (d *DB) HoldDurationStats() HoldStats {
	points := d.HoldScatter(5000)
	st := HoldStats{}
	if len(points) == 0 {
		return st
	}
	holds := make([]float64, 0, len(points))
	buckets := map[string]int{}
	var winHoldSum, lossHoldSum float64
	var winN, lossN int
	bestWinP, worstLossP := 0.0, 0.0
	bestWinSet, worstLossSet := false, false

	for _, p := range points {
		st.N++
		h := p.HoldMin
		holds = append(holds, h)
		if st.N == 1 || h > st.LongestHoldMin {
			st.LongestHoldMin = h
		}
		if st.N == 1 || (h > 0 && (st.ShortestHoldMin == 0 || h < st.ShortestHoldMin)) {
			if h > 0 {
				st.ShortestHoldMin = h
			}
		}
		st.AvgHoldMin += h
		b := holdBucket(h)
		buckets[b]++
		if h > 0 && h < 5 {
			st.FastExitCount++
			st.FastExitPnL += p.Profit
		}
		if p.Win {
			winN++
			winHoldSum += h
			if !bestWinSet || p.Profit > bestWinP {
				bestWinP, bestWinSet = p.Profit, true
				st.BestWinHoldMin = h
				st.BestWinProfit = p.Profit
			}
		} else {
			lossN++
			lossHoldSum += h
			if !worstLossSet || p.Profit < worstLossP {
				worstLossP, worstLossSet = p.Profit, true
				st.WorstLossHoldMin = h
				st.WorstLossProfit = p.Profit
			}
		}
	}
	if st.N > 0 {
		st.AvgHoldMin /= float64(st.N)
	}
	if winN > 0 {
		st.AvgWinHoldMin = winHoldSum / float64(winN)
	}
	if lossN > 0 {
		st.AvgLossHoldMin = lossHoldSum / float64(lossN)
	}
	// median
	for i := 0; i < len(holds); i++ {
		for j := i + 1; j < len(holds); j++ {
			if holds[j] < holds[i] {
				holds[i], holds[j] = holds[j], holds[i]
			}
		}
	}
	if n := len(holds); n > 0 {
		if n%2 == 1 {
			st.MedianHoldMin = holds[n/2]
		} else {
			st.MedianHoldMin = (holds[n/2-1] + holds[n/2]) / 2
		}
	}
	bestB, bestC := "", 0
	for b, c := range buckets {
		if c > bestC {
			bestB, bestC = b, c
		}
	}
	st.MostCommonBucket = bestB
	st.MostCommonCount = bestC
	return st
}

func (d *DB) HoldBucketSeries() (labels []string, values []float64) {
	order := []string{"0-5m", "5-15m", "15-30m", "30-60m", "1-2h", "2-4h", "4h+"}
	counts := map[string]int{}
	for _, p := range d.HoldScatter(5000) {
		counts[holdBucket(p.HoldMin)]++
	}
	for _, b := range order {
		labels = append(labels, b)
		values = append(values, float64(counts[b]))
	}
	return
}

type HoldScatterPoint struct {
	Ticket   int     `json:"ticket"`
	Symbol   string  `json:"symbol"`
	Strategy string  `json:"strategy"`
	HoldMin  float64 `json:"hold_min"`
	Profit   float64 `json:"profit"`
	Win      bool    `json:"win"`
	MfeBps   float64 `json:"mfe_bps"`
	MaeBps   float64 `json:"mae_bps"`
	TMfeMin  float64 `json:"t_mfe_min"`
	TMaeMin  float64 `json:"t_mae_min"`
}

type ExcursionStats struct {
	N            int     `json:"n"`
	AvgMfeBps    float64 `json:"avg_mfe_bps"`
	AvgMaeBps    float64 `json:"avg_mae_bps"`
	MaxMfeBps    float64 `json:"max_mfe_bps"`
	MaxMaeBps    float64 `json:"max_mae_bps"`
	AvgGiveback  float64 `json:"avg_giveback"` // (mfe - max(0,close_bps))/mfe when mfe>0
	WithExcursion int    `json:"with_excursion"`
}

type ExcursionPoint struct {
	Symbol    string  `json:"symbol"`
	Source    string  `json:"source"`
	Side      string  `json:"side"`
	ProfitBps float64 `json:"profit_bps"`
	HoldMin   float64 `json:"hold_min"`
	MfeBps    float64 `json:"mfe_bps"`
	MaeBps    float64 `json:"mae_bps"`
	TMfeMin   float64 `json:"t_mfe_min"`
	TMaeMin   float64 `json:"t_mae_min"`
	Win       bool    `json:"win"`
}

func parseExcursionJSON(raw string) (mfe, mae, tmfe, tmae float64) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return
	}
	var m map[string]float64
	if json.Unmarshal([]byte(raw), &m) != nil {
		return
	}
	return m["mfe_bps"], m["mae_bps"], m["t_mfe_min"], m["t_mae_min"]
}

func (d *DB) HoldScatter(limit int) []HoldScatterPoint {
	if limit <= 0 {
		limit = 400
	}
	rows, err := d.sql.Query(`SELECT ticket, symbol, COALESCE(strategy,''), COALESCE(comment,''), profit, open_time, close_time, COALESCE(features_json,'')
FROM trades WHERE `+liveTradeWhere+` ORDER BY id DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []HoldScatterPoint{}
	for rows.Next() {
		var ticket int
		var sym, strat, comment, openT, closeT, feats string
		var profit float64
		if rows.Scan(&ticket, &sym, &strat, &comment, &profit, &openT, &closeT, &feats) != nil {
			continue
		}
		if !isLiveTrade(strat, comment) {
			continue
		}
		o, c := parseTradeTime(openT), parseTradeTime(closeT)
		hold := 0.0
		if !o.IsZero() && !c.IsZero() {
			hold = c.Sub(o).Minutes()
			if hold < 0 {
				hold = 0
			}
		}
		mfe, mae, tmfe, tmae := parseExcursionJSON(feats)
		out = append(out, HoldScatterPoint{
			Ticket: ticket, Symbol: sym, Strategy: strat,
			HoldMin: hold, Profit: profit, Win: profit > 0,
			MfeBps: mfe, MaeBps: mae, TMfeMin: tmfe, TMaeMin: tmae,
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (d *DB) ExcursionStatsFromHold(points []HoldScatterPoint) ExcursionStats {
	st := ExcursionStats{N: len(points)}
	var sumMfe, sumMae float64
	for _, p := range points {
		if p.MfeBps <= 0 && p.MaeBps <= 0 {
			continue
		}
		st.WithExcursion++
		sumMfe += p.MfeBps
		sumMae += p.MaeBps
		if p.MfeBps > st.MaxMfeBps {
			st.MaxMfeBps = p.MfeBps
		}
		if p.MaeBps > st.MaxMaeBps {
			st.MaxMaeBps = p.MaeBps
		}
	}
	if st.WithExcursion > 0 {
		st.AvgMfeBps = sumMfe / float64(st.WithExcursion)
		st.AvgMaeBps = sumMae / float64(st.WithExcursion)
	}
	return st
}

func (d *DB) ExcursionStatsFromPoints(points []ExcursionPoint) ExcursionStats {
	st := ExcursionStats{N: len(points)}
	var sumMfe, sumMae, sumGb float64
	var gbN int
	for _, p := range points {
		if p.MfeBps <= 0 && p.MaeBps <= 0 {
			continue
		}
		st.WithExcursion++
		sumMfe += p.MfeBps
		sumMae += p.MaeBps
		if p.MfeBps > st.MaxMfeBps {
			st.MaxMfeBps = p.MfeBps
		}
		if p.MaeBps > st.MaxMaeBps {
			st.MaxMaeBps = p.MaeBps
		}
		if p.MfeBps > 1 {
			closeFav := p.ProfitBps
			if closeFav < 0 {
				closeFav = 0
			}
			gb := (p.MfeBps - closeFav) / p.MfeBps
			if gb < 0 {
				gb = 0
			}
			if gb > 1 {
				gb = 1
			}
			sumGb += gb
			gbN++
		}
	}
	if st.WithExcursion > 0 {
		st.AvgMfeBps = sumMfe / float64(st.WithExcursion)
		st.AvgMaeBps = sumMae / float64(st.WithExcursion)
	}
	if gbN > 0 {
		st.AvgGiveback = sumGb / float64(gbN)
	}
	return st
}

// ExcursionScatter pulls MFE/MAE from smile_episodes (lab/backtest/live) when factors have them.
func (d *DB) ExcursionScatter(limit int) []ExcursionPoint {
	if limit <= 0 {
		limit = 500
	}
	rows, err := d.sql.Query(`SELECT COALESCE(symbol,''), COALESCE(side_taken,''), profit_bps, COALESCE(factors_json,''), COALESCE(source,''), win
FROM smile_episodes ORDER BY id DESC LIMIT ?`, limit*3)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []ExcursionPoint{}
	for rows.Next() {
		var sym, side, feats, src string
		var profit float64
		var win int
		if rows.Scan(&sym, &side, &profit, &feats, &src, &win) != nil {
			continue
		}
		mfe, mae, tmfe, tmae := parseExcursionJSON(feats)
		if mfe <= 0 && mae <= 0 {
			continue
		}
		hold := 0.0
		var m map[string]float64
		if json.Unmarshal([]byte(feats), &m) == nil {
			hold = m["hold_min"]
		}
		out = append(out, ExcursionPoint{
			Symbol: sym, Source: src, Side: side, ProfitBps: profit, HoldMin: hold,
			MfeBps: mfe, MaeBps: mae, TMfeMin: tmfe, TMaeMin: tmae, Win: win != 0,
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}
