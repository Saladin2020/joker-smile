package engine

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"

	"smile/brain/internal/ml"
	"smile/brain/internal/news"
	"smile/brain/internal/store"
)

// BacktestReport summarizes one history replay → episodes → optional MLP train.
type BacktestReport struct {
	OK           bool               `json:"ok"`
	Running      bool               `json:"running"`
	Note         string             `json:"note,omitempty"`
	StartedAt    string             `json:"started_at,omitempty"`
	FinishedAt   string             `json:"finished_at,omitempty"`
	Bars         int                `json:"bars"`
	Symbols      int                `json:"symbols"`
	Episodes     int                `json:"episodes"`
	Wins         int                `json:"wins"`
	Hit          float64            `json:"hit"`
	ExpectBps    float64            `json:"expect_bps"`
	PerSymbol    map[string]btSym   `json:"per_symbol,omitempty"`
	Trained      bool               `json:"trained"`
	MLP          map[string]any     `json:"mlp,omitempty"`
	HistoryPath  string             `json:"history_path,omitempty"`
	Source       string             `json:"source"`
	Mode         string             `json:"mode"` // bootstrap | policy
}

type btSym struct {
	N    int     `json:"n"`
	Wins int     `json:"wins"`
	Hit  float64 `json:"hit"`
	Sum  float64 `json:"sum_bps"`
}

type btOutcome struct {
	Side      string
	ProfitBps float64
	Win       bool
	HoldMin   float64
	MfeBps    float64
	MaeBps    float64
	TMfeMin   float64
	TMaeMin   float64
	Detail    string // close|hl — how excursion was measured
}

func (e *Engine) BacktestStatus() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.btReport == nil {
		return map[string]any{"ok": true, "running": e.btRunning, "note": "no backtest yet"}
	}
	out := *e.btReport
	out.Running = e.btRunning
	return map[string]any{
		"ok": out.OK, "running": out.Running, "note": out.Note,
		"started_at": out.StartedAt, "finished_at": out.FinishedAt,
		"bars": out.Bars, "symbols": out.Symbols, "episodes": out.Episodes,
		"wins": out.Wins, "hit": out.Hit, "expect_bps": out.ExpectBps,
		"per_symbol": out.PerSymbol, "trained": out.Trained, "mlp": out.MLP,
		"history_path": out.HistoryPath, "source": out.Source, "mode": out.Mode,
	}
}

// StartHistoryBacktest replays EA history.json bars, labels buy/sell from
// forward TP/SL outcomes, writes smile_episodes (source=backtest), then
// optionally trains the deep MLP.
func (e *Engine) StartHistoryBacktest(train bool) map[string]any {
	e.mu.Lock()
	if e.btRunning {
		e.mu.Unlock()
		return map[string]any{"ok": true, "started": false, "already_running": true, "status": e.BacktestStatus()}
	}
	e.btRunning = true
	e.btReport = &BacktestReport{
		OK: true, Running: true, Source: "backtest", Mode: "bootstrap",
		StartedAt: time.Now().Format(time.RFC3339),
		Note:      "replaying history",
	}
	e.mu.Unlock()
	e.setActivity("backtest", "history replay → episodes", "busy", 5)

	go e.runHistoryBacktest(train)
	return map[string]any{"ok": true, "started": true, "train": train, "status": e.BacktestStatus()}
}

func (e *Engine) runHistoryBacktest(train bool) {
	defer func() {
		e.mu.Lock()
		e.btRunning = false
		if e.btReport != nil {
			e.btReport.Running = false
			e.btReport.FinishedAt = time.Now().Format(time.RFC3339)
		}
		e.mu.Unlock()
	}()

	// Ask EA for a fresh dump if possible (best-effort).
	_ = e.requestHistoryDump()

	path := e.cfg.Paths.HistoryFile()
	var hist store.HistoryPayload
	if err := store.ReadJSONFile(path, &hist); err != nil || len(hist.Series) == 0 {
		e.finishBT(false, "history.json missing/empty — wait EA WriteHistoryBars", path, nil)
		return
	}

	st := e.Settings()
	tp := st.SmileTPBps
	sl := st.SmileSLBps
	if tp <= 0 {
		tp = 18
	}
	if sl <= 0 {
		sl = 14
	}
	cost := st.SmileCostBps
	if cost <= 0 {
		cost = 2.5
	}
	holdMin := st.SmileMaxHoldMin
	if holdMin <= 0 {
		holdMin = 90
	}
	maxBars := int(math.Ceil(holdMin / 5.0)) // M5
	if maxBars < 3 {
		maxBars = 3
	}
	if maxBars > 48 {
		maxBars = 48
	}

	lookback := 24
	step := 3
	maxPerSym := 80
	spreadDef := 15.0
	if st.EAMaxSpreadPoints > 0 {
		spreadDef = math.Min(25, st.EAMaxSpreadPoints*0.45)
	}

	rep := &BacktestReport{
		OK: true, Running: true, Source: "backtest", Mode: "bootstrap",
		StartedAt: time.Now().Format(time.RFC3339),
		Bars:      hist.Bars, HistoryPath: path,
		PerSymbol: map[string]btSym{},
		Note:      "labeling buy/sell from forward outcomes",
	}
	e.mu.Lock()
	e.btReport = rep
	e.mu.Unlock()

	totalEp := 0
	wins := 0
	sumBps := 0.0
	symDone := 0

	for si, series := range hist.Series {
		closes := series.Closes
		rets := series.Returns
		times := series.Times
		n := len(closes)
		if n < lookback+maxBars+2 {
			continue
		}
		if len(rets) != n {
			// rebuild returns from closes if needed
			rets = make([]float64, n)
			for i := 1; i < n; i++ {
				if closes[i-1] > 0 {
					rets[i] = (closes[i] - closes[i-1]) / closes[i-1]
				}
			}
		}
		sym := series.Symbol
		wrote := 0
		symWins := 0
		symSum := 0.0

		for i := lookback; i < n-maxBars; i += step {
			if wrote >= maxPerSym {
				break
			}
			feat := featuresFromHistory(sym, closes, rets, times, i, lookback, spreadDef)
			buy := simulateSide("buy", closes, series.Highs, series.Lows, i, tp, sl, cost, maxBars)
			sell := simulateSide("sell", closes, series.Highs, series.Lows, i, tp, sl, cost, maxBars)
			best := buy
			if sell.ProfitBps > buy.ProfitBps {
				best = sell
			}
			// skip near-zero noise (no directional edge)
			if math.Abs(best.ProfitBps) < 0.5 && !best.Win {
				continue
			}
			feat.HoldMin = best.HoldMin
			feat.MfeBps = best.MfeBps
			feat.MaeBps = best.MaeBps
			feat.TMfeMin = best.TMfeMin
			feat.TMaeMin = best.TMaeMin
			bucket := pairBucket(sym, feat) + "|" + best.Side
			fj := ml.MarshalFeatures(feat)
			if e.database != nil {
				_ = e.database.InsertEpisode(sym, best.Side, best.Side, best.Win, best.ProfitBps, bucket, fj, "backtest")
				_, _ = e.database.UpsertPatternLearn(bucket, best.Side, fj, best.Win, best.ProfitBps)
			}
			wrote++
			totalEp++
			sumBps += best.ProfitBps
			if best.Win {
				wins++
				symWins++
			}
			symSum += best.ProfitBps
		}
		if wrote > 0 {
			hit := float64(symWins) / float64(wrote)
			rep.PerSymbol[sym] = btSym{N: wrote, Wins: symWins, Hit: hit, Sum: symSum}
			symDone++
		}
		pct := 10 + int(80*float64(si+1)/float64(len(hist.Series)))
		e.setActivity("backtest", fmt.Sprintf("%s episodes=%d", sym, totalEp), "busy", pct)
		e.mu.Lock()
		rep.Episodes = totalEp
		rep.Wins = wins
		rep.Symbols = symDone
		e.mu.Unlock()
	}

	hit := 0.0
	exp := 0.0
	if totalEp > 0 {
		hit = float64(wins) / float64(totalEp)
		exp = sumBps / float64(totalEp)
	}
	rep.Episodes = totalEp
	rep.Wins = wins
	rep.Hit = hit
	rep.ExpectBps = exp
	rep.Symbols = symDone
	rep.Bars = hist.Bars

	if totalEp < 10 {
		e.finishBT(false, fmt.Sprintf("too few episodes (%d) — need longer history", totalEp), path, rep)
		return
	}

	rep.OK = true
	rep.Note = fmt.Sprintf("bootstrap %d episodes hit=%.0f%% expect=%.2f bps", totalEp, hit*100, exp)
	if train {
		rep.Note += " · MLP train starting"
		rep.Trained = true // kicked off; metrics update after Train finishes
	}
	e.finishBT(true, rep.Note, path, rep)
	log.Printf("smile backtest: episodes=%d hit=%.3f expect=%.2f train=%v", totalEp, hit, exp, train)
	e.LogConsole("backtest", "ok", "backtest_done",
		fmt.Sprintf("%d episodes · hit=%.0f%% · expect=%.2f bps · symbols=%d", totalEp, hit*100, exp, symDone),
		"", map[string]any{"episodes": totalEp, "hit": hit, "expect_bps": exp, "train": train})
	e.setActivity("idle", rep.Note, "ok", 100)

	if train && e.mlp != nil {
		st2 := e.Settings()
		st2.SmileMLPEnabled = true
		e.ForceTrainMLP(st2)
		// refresh report MLP block shortly after background train
		go func() {
			time.Sleep(1500 * time.Millisecond)
			for i := 0; i < 60; i++ {
				e.trainMu.Lock()
				busy := e.mlpTraining
				e.trainMu.Unlock()
				if !busy {
					break
				}
				time.Sleep(400 * time.Millisecond)
			}
			info := e.mlp.Info()
			e.mu.Lock()
			if e.btReport != nil {
				e.btReport.Trained = info.Epochs > 0
				e.btReport.MLP = map[string]any{
					"ready": info.Ready, "samples": info.Samples, "epochs": info.Epochs,
					"acc": info.LastAcc, "loss": info.LastLoss, "trained_at": info.TrainedAt,
					"arch": info.Arch,
				}
				e.btReport.Note = fmt.Sprintf("bootstrap %d episodes hit=%.0f%% expect=%.2f · MLP acc=%.0f%% n=%d",
					totalEp, hit*100, exp, info.LastAcc*100, info.Samples)
			}
			e.mu.Unlock()
			e.setActivity("idle", fmt.Sprintf("MLP ready=%v acc=%.0f%%", info.Ready, info.LastAcc*100), "ok", 100)
		}()
	}
}

func (e *Engine) finishBT(ok bool, note, path string, rep *BacktestReport) {
	if rep == nil {
		rep = &BacktestReport{Source: "backtest", Mode: "bootstrap"}
	}
	rep.OK = ok
	rep.Note = note
	rep.HistoryPath = path
	rep.FinishedAt = time.Now().Format(time.RFC3339)
	rep.Running = false
	e.mu.Lock()
	e.btReport = rep
	e.btRunning = false
	e.mu.Unlock()
	if !ok {
		e.setActivity("idle", note, "warn", 100)
	}
}

func (e *Engine) requestHistoryDump() error {
	p := filepath.Join(e.cfg.Paths.DataDir, "history_request.json")
	return os.WriteFile(p, []byte(`{"ts":"`+time.Now().Format(time.RFC3339)+`","bars":500}`+"\n"), 0o644)
}

func simulateSide(side string, closes, highs, lows []float64, i int, tpBps, slBps, cost float64, maxBars int) btOutcome {
	entry := closes[i]
	out := btOutcome{Side: side, Detail: "close"}
	if entry <= 0 {
		return out
	}
	useHL := len(highs) == len(closes) && len(lows) == len(closes) && len(highs) > i
	if useHL {
		out.Detail = "hl"
	}
	end := i + maxBars
	if end >= len(closes) {
		end = len(closes) - 1
	}
	ex := Excursion{}
	for j := i + 1; j <= end; j++ {
		c := closes[j]
		if c <= 0 {
			continue
		}
		holdMin := float64(j-i) * 5.0
		// Prefer high/low for excursion + TP/SL hit detection when available.
		if useHL {
			h, l := highs[j], lows[j]
			if h <= 0 {
				h = c
			}
			if l <= 0 {
				l = c
			}
			var fav, adv float64
			if side == "buy" {
				fav = (h - entry) / entry * 10000
				adv = (l - entry) / entry * 10000
			} else {
				fav = (entry - l) / entry * 10000
				adv = (entry - h) / entry * 10000
			}
			UpdateExcursion(&ex, fav, holdMin)
			UpdateExcursion(&ex, adv, holdMin)
			// Conservative path: check SL before TP inside bar (worst-case).
			if adv <= -slBps {
				out.ProfitBps = -slBps - cost
				out.Win = false
				out.HoldMin = holdMin
				out.MfeBps, out.MaeBps = ex.MfeBps, ex.MaeBps
				out.TMfeMin, out.TMaeMin = ex.TMfeMin, ex.TMaeMin
				return out
			}
			if fav >= tpBps {
				out.ProfitBps = tpBps - cost
				out.Win = out.ProfitBps > 0
				out.HoldMin = holdMin
				out.MfeBps, out.MaeBps = ex.MfeBps, ex.MaeBps
				out.TMfeMin, out.TMaeMin = ex.TMfeMin, ex.TMaeMin
				return out
			}
		}
		var bps float64
		if side == "buy" {
			bps = (c - entry) / entry * 10000
		} else {
			bps = (entry - c) / entry * 10000
		}
		UpdateExcursion(&ex, bps, holdMin)
		if !useHL {
			if bps >= tpBps {
				out.ProfitBps = bps - cost
				out.Win = out.ProfitBps > 0
				out.HoldMin = holdMin
				out.MfeBps, out.MaeBps = ex.MfeBps, ex.MaeBps
				out.TMfeMin, out.TMaeMin = ex.TMfeMin, ex.TMaeMin
				return out
			}
			if bps <= -slBps {
				out.ProfitBps = bps - cost
				out.Win = false
				out.HoldMin = holdMin
				out.MfeBps, out.MaeBps = ex.MfeBps, ex.MaeBps
				out.TMfeMin, out.TMaeMin = ex.TMfeMin, ex.TMaeMin
				return out
			}
		}
		if j == end {
			out.ProfitBps = bps - cost
			out.Win = out.ProfitBps > 0
			out.HoldMin = holdMin
			out.MfeBps, out.MaeBps = ex.MfeBps, ex.MaeBps
			out.TMfeMin, out.TMaeMin = ex.TMfeMin, ex.TMaeMin
			return out
		}
	}
	out.ProfitBps = -cost
	out.HoldMin = float64(maxBars) * 5
	out.MfeBps, out.MaeBps = ex.MfeBps, ex.MaeBps
	out.TMfeMin, out.TMaeMin = ex.TMfeMin, ex.TMaeMin
	return out
}

func featuresFromHistory(sym string, closes, rets []float64, times []int64, i, lookback int, spread float64) ml.Features {
	ret := 0.0
	if i < len(rets) {
		ret = rets[i]
	} else if i > 0 && closes[i-1] > 0 {
		ret = (closes[i] - closes[i-1]) / closes[i-1]
	}
	// H1 blend ≈ last 12 M5 bars
	retH1 := 0.0
	nH := 12
	if i >= nH {
		p0, p1 := closes[i-nH], closes[i]
		if p0 > 0 {
			retH1 = (p1 - p0) / p0
		}
	}
	retBlend := ret
	if retH1 != 0 {
		retBlend = ret*0.7 + retH1*0.3
	}

	rsi := rsiFromCloses(closes, i, 14)
	sto := rsi
	mom := math.Abs(ret) * 80
	if mom > 1 {
		mom = 1
	}
	lo, hi := closes[i], closes[i]
	from := i - lookback
	if from < 0 {
		from = 0
	}
	for k := from; k <= i; k++ {
		if closes[k] < lo {
			lo = closes[k]
		}
		if closes[k] > hi {
			hi = closes[k]
		}
	}
	rangePos := 0.0
	if hi > lo {
		rangePos = clamp(((closes[i]-lo)/(hi-lo))*2-1, -1, 1)
	}
	atr := atrProxy(closes, i, 14)
	atrBps := 0.0
	if closes[i] > 0 {
		atrBps = atr / closes[i] * 10000 / 20 // soft scale like live
	}
	macdH := macdHistNorm(closes, i)

	hour := 12.0
	tAt := time.Now()
	if i < len(times) && times[i] > 0 {
		tAt = time.Unix(times[i], 0).UTC()
		hour = float64(tAt.Hour())
	}
	newsNear := news.NearScore(sym, tAt, 60)

	return ml.Features{
		Ret:      retBlend,
		Momentum: mom,
		RangePos: rangePos,
		RSI:      rsi,
		Sto:      sto,
		MacdH:    macdH,
		AtrBps:   atrBps,
		Spread:   spread,
		SessionH: hour / 24,
		HoldCost: 0.1,
		NewsNear: newsNear,
	}
}

func rsiFromCloses(closes []float64, i, period int) float64 {
	if period < 2 || i < period {
		return clamp(0, -1, 1)
	}
	var gain, loss float64
	for k := i - period + 1; k <= i; k++ {
		d := closes[k] - closes[k-1]
		if d >= 0 {
			gain += d
		} else {
			loss -= d
		}
	}
	if loss < 1e-12 {
		return 1
	}
	rs := gain / loss
	rsi := 100 - (100 / (1 + rs))
	return clamp((rsi-50)/50, -1, 1)
}

func atrProxy(closes []float64, i, period int) float64 {
	if i < 1 {
		return 0
	}
	n := period
	if i < n {
		n = i
	}
	var sum float64
	for k := i - n + 1; k <= i; k++ {
		sum += math.Abs(closes[k] - closes[k-1])
	}
	return sum / float64(n)
}

func macdHistNorm(closes []float64, i int) float64 {
	if i < 26 {
		return 0
	}
	ema := func(period int) float64 {
		k := 2.0 / (float64(period) + 1)
		v := closes[i-period]
		for j := i - period + 1; j <= i; j++ {
			v = closes[j]*k + v*(1-k)
		}
		return v
	}
	line := ema(12) - ema(26)
	atr := atrProxy(closes, i, 14)
	if atr <= 1e-12 {
		return clamp(line*1e4, -1, 1)
	}
	return clamp(line/atr, -1, 1)
}
