package engine

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"smile/brain/internal/db"
	"smile/brain/internal/ml"
	"smile/brain/internal/news"
	"smile/brain/internal/store"
)

// Factor bucket: discretize features so patterns stay compact (ไม่บวม).
// Layout: r=RSI m=momentum g=range t=ret s=session p=spread n=news a=atr v=macd/sto vote
func factorBucket(f ml.Features) string {
	rsi := bin3(f.RSI)
	mom := bin3(f.Momentum*2 - 1) // 0..1 → -1..+1 around mid
	rng := bin3(f.RangePos)
	ret := bin3(f.Ret * 50)
	sess := int(math.Floor(f.SessionH * 4))
	if sess < 0 {
		sess = 0
	}
	if sess > 3 {
		sess = 3
	}
	spr := 0
	if f.Spread > 20 {
		spr = 2
	} else if f.Spread > 10 {
		spr = 1
	}
	news := 0
	if f.NewsNear > 0.5 {
		news = 1
	}
	atr := 0
	if f.AtrBps > 12 {
		atr = 2
	} else if f.AtrBps > 6 {
		atr = 1
	}
	return fmt.Sprintf("r%d_m%d_g%d_t%d_s%d_p%d_n%d_a%d", rsi, mom, rng, ret, sess, spr, news, atr)
}

// pairBucket separates learning/promote per symbol: EURUSDm|r0_m0_...
func pairBucket(symbol string, f ml.Features) string {
	sym := strings.TrimSpace(symbol)
	if sym == "" {
		return factorBucket(f)
	}
	return sym + "|" + factorBucket(f)
}

// normalizePairBase ensures base bucket includes symbol (migrates old lab rows).
func normalizePairBase(symbol, base string) string {
	base = strings.TrimSpace(base)
	symbol = strings.TrimSpace(symbol)
	if base == "" {
		return symbol
	}
	if symbol == "" {
		return base
	}
	if strings.HasPrefix(base, symbol+"|") {
		return base
	}
	// old: r0_m0_...  or already side-suffixed without symbol
	if strings.HasPrefix(base, "r") {
		return symbol + "|" + base
	}
	return base
}

func bin3(v float64) int {
	if v < -0.25 {
		return -1
	}
	if v > 0.25 {
		return 1
	}
	return 0
}

func featuresFromTick(sym store.SymbolTick, hourUTC float64) ml.Features {
	ret := sym.RetM5
	eaLive := sym.AtrBps > 0 || sym.ATR > 0 || (sym.RSI > 0 && sym.RSI <= 100)

	rsi := clamp(ret*200, -1, 1)
	sto := rsi
	mom := math.Abs(ret) * 80
	if mom > 1 {
		mom = 1
	}
	rangePos := clamp(ret*100, -1, 1)
	atrBps := 0.0
	macdH := 0.0

	if eaLive {
		rsi = clamp((sym.RSI-50)/50, -1, 1)
		if sym.Sto > 0 {
			sto = clamp((sym.Sto-50)/50, -1, 1)
		}
		if sym.Momentum > 0 {
			mom = sym.Momentum
			if mom > 1 {
				mom = 1
			}
		}
		rangePos = clamp(sym.RangePos, -1, 1)
		atrBps = sym.AtrBps
		if atrBps <= 0 && sym.ATR > 0 {
			mid := (sym.Bid + sym.Ask) / 2
			if mid <= 0 {
				mid = sym.Bid
			}
			if mid > 0 {
				atrBps = sym.ATR / mid * 10000
			}
		}
		if sym.MacdH != 0 {
			if sym.ATR > 0 {
				macdH = clamp(sym.MacdH/sym.ATR, -1, 1)
			} else {
				macdH = clamp(sym.MacdH*1e4, -1, 1)
			}
		}
	}

	hold := 0.1
	cost := math.Abs(sym.SwapLong) + math.Abs(sym.SwapShort)
	if cost > 0 {
		hold = clamp(cost/40.0, 0.05, 1)
	}
	newsNear := news.NearScore(sym.Symbol, time.Now(), 60)
	retBlend := ret
	if sym.RetH1 != 0 {
		retBlend = ret*0.7 + sym.RetH1*0.3
	}
	return ml.Features{
		Ret:      retBlend,
		Momentum: mom,
		RangePos: rangePos,
		RSI:      rsi,
		Sto:      sto,
		MacdH:    macdH,
		AtrBps:   atrBps / 20, // soft scale ~0..2 as model expects
		Spread:   sym.Spread,
		SessionH: hourUTC / 24,
		HoldCost: hold,
		NewsNear: newsNear,
	}
}

func opposite(side string) string {
	if strings.EqualFold(side, "buy") {
		return "sell"
	}
	return "buy"
}

func (e *Engine) persistLabOpenLocked() {
	if e.database == nil {
		return
	}
	rows := make([]db.LabOpenRow, 0, len(e.labOpen))
	for _, p := range e.labOpen {
		rows = append(rows, db.LabOpenRow{
			ID: p.ID, Symbol: p.Symbol, Side: p.Side, Entry: p.Entry,
			EntryTS: p.EntryTS.Format(time.RFC3339Nano),
			TPBps: p.TPBps, SLBps: p.SLBps, MaxHold: p.MaxHold,
			Bucket: p.Bucket, FeatJSON: p.FeatJSON, Explore: p.Explore,
		})
	}
	if err := e.database.ReplaceLabOpen(rows); err != nil {
		// best-effort; next mutation / Stop will retry
		return
	}
}

func (e *Engine) restoreLabOpen() int {
	if e.database == nil {
		return 0
	}
	rows, err := e.database.ListLabOpen()
	if err != nil || len(rows) == 0 {
		return 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.labOpen = e.labOpen[:0]
	for _, r := range rows {
		ts, err := time.Parse(time.RFC3339Nano, r.EntryTS)
		if err != nil {
			ts, err = time.Parse(time.RFC3339, r.EntryTS)
		}
		if err != nil {
			ts = time.Now()
		}
		feat, _ := ml.UnmarshalFeatures(r.FeatJSON)
		bucket := normalizePairBase(r.Symbol, r.Bucket)
		e.labOpen = append(e.labOpen, labPos{
			ID: r.ID, Symbol: r.Symbol, Side: r.Side, Entry: r.Entry, EntryTS: ts,
			TPBps: r.TPBps, SLBps: r.SLBps, MaxHold: r.MaxHold,
			Bucket: bucket, Factors: feat, FeatJSON: r.FeatJSON, Explore: r.Explore,
		})
		// keep explore cooldown so restart does not immediately re-fire same symbols
		if prev, ok := e.lastFire[r.Symbol]; !ok || ts.After(prev) {
			e.lastFire[r.Symbol] = ts
		}
	}
	e.persistLabOpenLocked() // rewrite buckets with SYMBOL|… after migrate
	e.note = fmt.Sprintf("restored %d lab open after restart", len(e.labOpen))
	return len(e.labOpen)
}

func (e *Engine) updateLabPositions(st Settings) {
	v := e.mem.View()
	priceOf := map[string]float64{}
	for _, s := range v.Market.Symbols {
		mid := (s.Bid + s.Ask) / 2
		if mid <= 0 {
			mid = s.Bid
		}
		priceOf[s.Symbol] = mid
	}
	now := time.Now()
	e.mu.Lock()
	open := append([]labPos(nil), e.labOpen...)
	e.mu.Unlock()

	closed := make([]struct {
		p          labPos
		net        float64
		exitReason string
		holdMin    float64
	}, 0)
	liveExc := map[string]Excursion{}
	for _, p := range open {
		px, ok := priceOf[p.Symbol]
		if !ok || px <= 0 {
			continue
		}
		var moveBps float64
		if p.Side == "buy" {
			moveBps = (px - p.Entry) / p.Entry * 10000
		} else {
			moveBps = (p.Entry - px) / p.Entry * 10000
		}
		holdMin := now.Sub(p.EntryTS).Minutes()
		ex := p.Exc
		UpdateExcursion(&ex, moveBps, holdMin)
		liveExc[p.ID] = ex
		exitReason := ""
		if moveBps >= p.TPBps {
			exitReason = "tp"
		} else if moveBps <= -p.SLBps {
			exitReason = "sl"
		} else if holdMin >= p.MaxHold {
			exitReason = "time"
		}
		if exitReason == "" {
			continue
		}
		p.Exc = ex
		closed = append(closed, struct {
			p          labPos
			net        float64
			exitReason string
			holdMin    float64
		}{p, moveBps - st.SmileCostBps, exitReason, holdMin})
	}
	// Persist excursion on still-open lab tickets.
	if len(liveExc) > 0 {
		e.mu.Lock()
		for i := range e.labOpen {
			if ex, ok := liveExc[e.labOpen[i].ID]; ok {
				e.labOpen[i].Exc = ex
			}
		}
		e.mu.Unlock()
	}
	// DB / model updates outside e.mu
	for _, c := range closed {
		e.learnEpisode(c.p, c.net, c.exitReason, c.holdMin)
	}
	if len(closed) == 0 {
		return
	}
	closedID := map[string]bool{}
	for _, c := range closed {
		closedID[c.p.ID] = true
	}
	e.mu.Lock()
	next := e.labOpen[:0]
	for _, p := range e.labOpen {
		if !closedID[p.ID] {
			next = append(next, p)
		}
	}
	e.labOpen = next
	e.persistLabOpenLocked()
	e.mu.Unlock()
}

func (e *Engine) learnEpisode(p labPos, netBps float64, exitReason string, holdMin float64) {
	win := netBps > 0
	sideTaken := p.Side
	sideLabel := sideTaken
	// ผิด → เก็บฝั่งตรงข้ามว่าเหตุการณ์นี้ควรออกไม้นั้น
	if !win {
		sideLabel = opposite(sideTaken)
	}
	base := normalizePairBase(p.Symbol, p.Bucket)
	bucket := base + "|" + sideLabel
	feat := p.Factors
	feat.HoldMin = holdMin
	applyExcursion(&feat, p.Exc)
	featJSON := ml.MarshalFeatures(feat)
	src := "lab_" + exitReason
	if !win && holdMin > 0 && holdMin < 5 {
		src = "lab_" + exitReason + "_short" // held < 5m then lost
	}
	if e.database != nil {
		_ = e.database.InsertEpisode(p.Symbol, sideTaken, sideLabel, win, netBps, bucket, featJSON, src)
		// pattern learn: correct side gets the credit (win on taken, or flip on loss)
		learnWin := true
		learnBps := netBps
		w := 1.0
		if !win {
			learnBps = -netBps // flipped side hypothetical positive magnitude
			if holdMin > 0 && holdMin < 5 {
				w = 1.25 // short-hold losses weigh more
			}
		}
		_, _ = e.database.UpsertPatternLearn(bucket, sideLabel, featJSON, learnWin, learnBps*w)
		// also record the taken-side outcome as negative evidence when loss
		if !win {
			takenBucket := base + "|" + sideTaken
			_, _ = e.database.UpsertPatternLearn(takenBucket, sideTaken, featJSON, false, netBps*w)
		}
	}
	if e.model != nil {
		label := 1.0
		if !win {
			label = 0.0
		}
		e.model.OnlineUpdateFor(ml.FamilyDirectional, feat, label, 0.05)
	}
	e.observeSymbolOutcome(p.Symbol, win, netBps, holdMin, e.Settings())
	// Deep MLP is batch-trained from episodes (lab-friendly); see maybeTrainMLP.
	level := "ok"
	if !win {
		level = "warn"
	}
	e.LogConsole("lab", level, "lab_close "+exitReason,
		fmt.Sprintf("%s %s · %.1f bps · hold %.0fm · mfe=%.1f mae=%.1f · label %s",
			p.Side, p.Symbol, netBps, holdMin, p.Exc.MfeBps, p.Exc.MaeBps, sideLabel),
		p.Symbol, map[string]any{
			"bucket": bucket, "win": win, "source": src, "side_taken": sideTaken,
			"mfe_bps": p.Exc.MfeBps, "mae_bps": p.Exc.MaeBps,
			"t_mfe_min": p.Exc.TMfeMin, "t_mae_min": p.Exc.TMaeMin,
		})
}

func (e *Engine) ForceTrainMLP(st Settings) {
	st.SmileMLPEnabled = true
	e.maybeTrainMLP(st)
}

func (e *Engine) maybeTrainMLP(st Settings) {
	if !st.SmileMLPEnabled || e.mlp == nil || e.database == nil {
		return
	}
	e.trainMu.Lock()
	if e.mlpTraining {
		e.trainMu.Unlock()
		return
	}
	e.mlpTraining = true
	e.trainMu.Unlock()

	go func() {
		defer func() {
			e.trainMu.Lock()
			e.mlpTraining = false
			e.trainMu.Unlock()
		}()
		rows, err := e.database.ListEpisodesForTrain(st.SmileMaxEpisodes)
		if err != nil || len(rows) < 10 {
			return
		}
		samples := make([]ml.EpisodeSample, 0, len(rows))
		for _, r := range rows {
			feat, ok := ml.UnmarshalFeatures(r.FactorsJSON)
			if !ok {
				continue
			}
			side := r.SideLabel
			if side != "buy" && side != "sell" {
				continue
			}
			w := 1.0 + math.Min(3, math.Abs(r.ProfitBps)/10)
			src := strings.ToLower(r.Source)
			manual := strings.Contains(src, "manual") || src == "live_flatten"
			if manual {
				w *= 1.45
			}
			samples = append(samples, ml.EpisodeSample{
				Features: feat, Side: side, Weight: w,
				ProfitBps: r.ProfitBps, Win: r.Win,
				Source: r.Source, Manual: manual,
			})
		}
		if len(samples) < 10 {
			return
		}
		epochs := st.SmileMLPEpochs
		if epochs <= 0 {
			epochs = 8
		}
		// Cap work so backtest→train stays responsive
		if len(samples) > 4000 {
			samples = samples[:4000]
		}
		e.setActivity("mlp_train", fmt.Sprintf("deep MLP train n=%d ep=%d", len(samples), epochs), "busy", 40)
		info := e.mlp.Train(samples, epochs, 0.02, time.Now().UnixNano())
		if e.mlpPath != "" {
			_ = e.mlp.Save(e.mlpPath)
		}
		e.setActivity("idle", fmt.Sprintf("MLP acc=%.0f%% loss=%.3f n=%d", info.LastAcc*100, info.LastLoss, info.Samples), "ok", 100)
		log.Printf("smile mlp: trained samples=%d epochs=%d acc=%.3f loss=%.4f", info.Samples, info.Epochs, info.LastAcc, info.LastLoss)
	}()
}

func (e *Engine) openLabExplore(st Settings, market store.MarketSnapshot) *store.Signal {
	if len(market.Symbols) == 0 {
		return nil
	}
	e.mu.Lock()
	if len(e.labOpen) >= 8 {
		e.mu.Unlock()
		return nil
	}
	sym := market.Symbols[e.rng.Intn(len(market.Symbols))]
	if sym.Bid <= 0 || sym.Ask <= 0 {
		e.mu.Unlock()
		return nil
	}
	key := sym.Symbol
	if t, ok := e.lastFire[key]; ok && time.Since(t) < 2*time.Minute {
		e.mu.Unlock()
		return nil
	}
	// release before MLP Predict — never hold e.mu across mlp.mu (deadlock with Train)
	rollSell := e.rng.Float64() < 0.5
	biasRoll := e.rng.Float64()
	e.mu.Unlock()

	hour := float64(time.Now().UTC().Hour())
	feat := featuresFromTick(sym, hour)
	bucket := pairBucket(sym.Symbol, feat)
	side := "buy"
	mlpSide, mlpConf := "", 0.0
	var mlpParams ml.TradeParams
	usedMLP := false
	if st.SmileMLPEnabled && e.mlp != nil && e.mlp.Ready(10) && st.SmileMLPExploreBias > 0 {
		mlpSide, mlpConf, _, _, mlpParams = e.mlp.Predict(feat)
		if biasRoll < st.SmileMLPExploreBias && mlpConf >= st.SmileMLPMinConf*0.85 {
			side = mlpSide
			usedMLP = true
		} else if rollSell {
			side = "sell"
		}
	} else if rollSell {
		side = "sell"
	}
	if !usedMLP && st.SmileMLPEnabled && e.mlp != nil && e.mlp.Ready(10) {
		_, mlpConf, _, _, mlpParams = e.mlp.Predict(feat)
	}
	if ok, _ := e.entryVeto(sym, feat, st, mlpConf, mlpParams); !ok {
		e.mu.Lock()
		e.lastFire[key] = time.Now()
		e.mu.Unlock()
		return nil
	}
	if ok, _ := e.themeAllows(market, sym.Symbol, st, mlpConf, mlpParams); !ok {
		e.mu.Lock()
		e.lastFire[key] = time.Now()
		e.mu.Unlock()
		return nil
	}

	tpBps, slBps, maxHold := st.SmileTPBps, st.SmileSLBps, st.SmileMaxHoldMin
	slPts, tpPts := st.SmileSLPoints, st.SmileTPPoints
	if st.SmileUsePairBase {
		slPts, tpPts, maxHold = e.symbolBaselines(sym.Symbol, st)
	}
	risk := st.SmileExploreScale
	holdMin := int(math.Round(maxHold))
	if st.SmileMLPAdaptParams && e.mlp != nil && e.mlp.Ready(10) {
		if sl2, tp2, hold2, risk2, ok := ml.BlendEntry(slPts, tpPts, maxHold, risk, mlpConf, st.SmileMLPMinConf, mlpParams); ok {
			slPts, tpPts, maxHold, risk = sl2, tp2, hold2, risk2
			holdMin = int(math.Round(maxHold))
			tpBps = st.SmileTPBps * mlpParams.TPMul
			slBps = st.SmileSLBps * mlpParams.SLMul
		}
	}
	fj := ml.MarshalFeatures(feat)
	entry := (sym.Bid + sym.Ask) / 2
	id := fmt.Sprintf("lab-%d", time.Now().UnixNano())

	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.labOpen) >= 8 {
		return nil
	}
	e.labOpen = append(e.labOpen, labPos{
		ID: id, Symbol: sym.Symbol, Side: side, Entry: entry, EntryTS: time.Now(),
		TPBps: tpBps, SLBps: slBps, MaxHold: maxHold,
		Bucket: bucket, Factors: feat, FeatJSON: fj, Explore: true,
	})
	e.lastFire[key] = time.Now()
	e.persistLabOpenLocked()

	explain := []string{"explore", "bucket=" + bucket, "side=" + side}
	conf := 0.5
	reasons := "random explore bucket=" + bucket
	if usedMLP {
		explain = append(explain, fmt.Sprintf("mlp=%s conf=%.2f", mlpSide, mlpConf))
		conf = clamp(mlpConf, 0.5, 0.95)
		reasons = fmt.Sprintf("mlp-guided explore %s conf=%.2f bucket=%s", side, mlpConf, bucket)
	}
	if st.SmileMLPAdaptParams && mlpConf >= st.SmileMLPMinConf*0.9 {
		explain = append(explain, fmt.Sprintf("adapt tp×%.2f sl×%.2f hold×%.2f risk×%.2f be=%.0f trail=%.0f part=%.0f/%.0f%% newsV=%.2f theme=%.1f",
			mlpParams.TPMul, mlpParams.SLMul, mlpParams.HoldMul, mlpParams.RiskMul,
			mlpParams.BEBps, mlpParams.TrailActivateBps, mlpParams.PartialBps, mlpParams.PartialPct*100,
			mlpParams.NewsVeto, mlpParams.ThemeMax))
	}

	return &store.Signal{
		Action: side, Symbol: sym.Symbol, Strategy: "smile_explore",
		Confidence: conf, Reasons: reasons,
		SLPoints: slPts, TPPoints: tpPts,
		RiskScale: risk, MaxHoldMinutes: holdMin,
		Explain:  explain,
		MLFamily: "smile_mlp",
		MLFeatures: ml.ToMap(feat),
	}
}

func (e *Engine) matchLivePattern(st Settings, market store.MarketSnapshot) *store.Signal {
	if e.database == nil || st.SmileExploreOnly {
		return nil
	}
	live, err := e.database.LivePatterns()
	if err != nil || len(live) == 0 {
		return nil
	}
	if market.OpenTrades >= st.SmileLiveMaxOpen {
		return nil
	}
	hour := float64(time.Now().UTC().Hour())
	for _, sym := range market.Symbols {
		if sym.Bid <= 0 {
			continue
		}
		feat := featuresFromTick(sym, hour)
		base := pairBucket(sym.Symbol, feat)
		for _, p := range live {
			// only patterns belonging to this symbol
			if !strings.HasPrefix(p.Bucket, sym.Symbol+"|") {
				continue
			}
			want := base + "|" + p.Side
			if p.Bucket != want && !strings.HasPrefix(p.Bucket, base+"|") {
				continue
			}
			if p.Side != "" && !strings.HasSuffix(p.Bucket, "|"+p.Side) && p.Bucket != want {
				continue
			}
			side := p.Side
			if side == "" {
				parts := strings.Split(p.Bucket, "|")
				if len(parts) > 1 {
					side = parts[len(parts)-1]
				}
			}
			if side != "buy" && side != "sell" {
				continue
			}
			if p.Hit < st.SmilePromoteHit || p.N < st.SmilePromoteMinN {
				continue
			}
			conf := clamp(0.5+p.Hit*0.4, 0.5, 0.95)
			if conf < st.MinMLConfidence {
				continue
			}
			baseBucket := base
			explain := []string{"live_pattern", "bucket=" + baseBucket, p.Bucket, fmt.Sprintf("expect_bps=%.2f", p.ExpectBps)}
			mlpConf := 0.0
			var mlpParams ml.TradeParams
			if st.SmileMLPEnabled && e.mlp != nil {
				if st.SmileMLPGateLive && !e.mlp.Ready(10) {
					continue // wait until deep model has enough lab data
				}
				var mlpSide string
				mlpSide, mlpConf, _, _, mlpParams = e.mlp.Predict(feat)
				explain = append(explain, fmt.Sprintf("mlp=%s conf=%.2f", mlpSide, mlpConf))
				if st.SmileMLPGateLive {
					if mlpSide != side || mlpConf < st.SmileMLPMinConf {
						continue
					}
					conf = clamp((conf+mlpConf)/2, 0.55, 0.98)
				}
			}
			if ok, why := e.entryVeto(sym, feat, st, mlpConf, mlpParams); !ok {
				explain = append(explain, "veto="+why)
				continue
			}
			if ok, why := e.themeAllows(market, sym.Symbol, st, mlpConf, mlpParams); !ok {
				explain = append(explain, "veto="+why)
				continue
			}
			slPts, tpPts := st.SmileSLPoints, st.SmileTPPoints
			holdF := st.SmileMaxHoldMin
			if st.SmileUsePairBase {
				slPts, tpPts, holdF = e.symbolBaselines(sym.Symbol, st)
				explain = append(explain, fmt.Sprintf("pair_base sl=%d tp=%d hold=%.0f", slPts, tpPts, holdF))
			}
			risk := st.SmileRiskScale
			holdMin := int(math.Round(holdF))
			if holdMin <= 0 {
				holdMin = st.EAMaxHoldMin
			}
			if st.SmileMLPAdaptParams && e.mlp != nil && e.mlp.Ready(10) {
				if sl2, tp2, hold2, risk2, ok := ml.BlendEntry(slPts, tpPts, float64(holdMin), risk, mlpConf, st.SmileMLPMinConf, mlpParams); ok {
					slPts, tpPts, risk = sl2, tp2, risk2
					holdMin = int(math.Round(hold2))
					explain = append(explain, fmt.Sprintf("adapt tp×%.2f sl×%.2f hold×%.2f risk×%.2f be=%.0f trail=%.0f part=%.0f/%.0f%% → sl=%d tp=%d hold=%dm",
						mlpParams.TPMul, mlpParams.SLMul, mlpParams.HoldMul, mlpParams.RiskMul,
						mlpParams.BEBps, mlpParams.TrailActivateBps, mlpParams.PartialBps, mlpParams.PartialPct*100,
						slPts, tpPts, holdMin))
				}
			}
			e.mu.Lock()
			if t, ok := e.lastFire["live:"+sym.Symbol]; ok && time.Since(t) < 5*time.Minute {
				e.mu.Unlock()
				continue
			}
			e.lastFire["live:"+sym.Symbol] = time.Now()
			e.mu.Unlock()
			return &store.Signal{
				Action: side, Symbol: sym.Symbol, Strategy: "smile_live",
				Confidence: conf,
				Reasons:    fmt.Sprintf("pattern %s hit=%.0f%% n=%d exp=%.1f", p.Bucket, p.Hit*100, p.N, p.ExpectBps),
				SLPoints:   slPts, TPPoints: tpPts,
				RiskScale: risk, MaxHoldMinutes: holdMin,
				Explain:  explain,
				MLFamily: "smile_mlp",
				MLFeatures: ml.ToMap(feat),
			}
		}
	}
	return nil
}

func (e *Engine) maybeAutoPromote(st Settings) {
	if !st.SmileAutoPromote || e.database == nil {
		return
	}
	patterns, err := e.database.ListPatterns(500)
	if err != nil {
		return
	}
	netFloor := st.SmilePromoteExpect
	if st.SmileCostBps > netFloor {
		netFloor = st.SmileCostBps
	}
	for _, p := range patterns {
		if p.Status == "live" {
			// demote weak live
			if p.N >= st.SmilePromoteMinN && (p.Hit < st.SmilePromoteHit-0.08 || p.ExpectBps < 0) {
				_ = e.database.SetPatternStatus(p.Bucket, "lab", "auto demote weak live")
				e.LogConsole("promote", "warn", "auto → lab",
					fmt.Sprintf("weak live n=%d hit=%.0f%% expect=%.1f", p.N, p.Hit*100, p.ExpectBps),
					"", map[string]any{"bucket": p.Bucket})
			}
			continue
		}
		if p.N < st.SmilePromoteMinN || p.Hit < st.SmilePromoteHit || p.ExpectBps <= netFloor {
			continue
		}
		to := "candidate"
		if p.Status == "candidate" || p.N >= st.SmilePromoteMinN*2 {
			to = "live"
		}
		if p.Status != to {
			_ = e.database.SetPatternStatus(p.Bucket, to, "auto promote")
			e.LogConsole("promote", "ok", "auto → "+to,
				fmt.Sprintf("n=%d hit=%.0f%% expect=%.1f", p.N, p.Hit*100, p.ExpectBps),
				"", map[string]any{"bucket": p.Bucket, "from": p.Status, "to": to})
		}
	}
}

func (e *Engine) PromotePattern(bucket string, force bool) (map[string]any, error) {
	if e.database == nil {
		return nil, fmt.Errorf("no db")
	}
	p, err := e.database.GetPattern(bucket)
	if err != nil {
		return nil, err
	}
	st := e.Settings()
	to := "candidate"
	if p.Status == "candidate" || force {
		to = "live"
	}
	if !force {
		if p.N < st.SmilePromoteMinN {
			return nil, fmt.Errorf("need n>=%d (have %d)", st.SmilePromoteMinN, p.N)
		}
		if p.Hit < st.SmilePromoteHit {
			return nil, fmt.Errorf("hit %.2f < %.2f", p.Hit, st.SmilePromoteHit)
		}
	}
	if err := e.database.SetPatternStatus(bucket, to, "manual promote"); err != nil {
		return nil, err
	}
	e.LogConsole("promote", "ok", "manual → "+to, bucket, "", map[string]any{
		"bucket": bucket, "force": force, "n": p.N, "hit": p.Hit,
	})
	return map[string]any{"ok": true, "bucket": bucket, "status": to}, nil
}

func (e *Engine) DemotePattern(bucket string) (map[string]any, error) {
	if e.database == nil {
		return nil, fmt.Errorf("no db")
	}
	if err := e.database.SetPatternStatus(bucket, "lab", "manual demote"); err != nil {
		return nil, err
	}
	e.LogConsole("promote", "warn", "manual → lab", bucket, "", map[string]any{"bucket": bucket})
	return map[string]any{"ok": true, "bucket": bucket, "status": "lab"}, nil
}

func (e *Engine) LabSnapshot() map[string]any {
	st := e.Settings()
	stats := map[string]any{}
	var patterns []db.Pattern
	if e.database != nil {
		stats = e.database.EpisodeStats()
		patterns, _ = e.database.ListPatterns(100)
	}
	e.mu.Lock()
	open := make([]map[string]any, 0, len(e.labOpen))
	for _, p := range e.labOpen {
		open = append(open, map[string]any{
			"id": p.ID, "symbol": p.Symbol, "side": p.Side, "bucket": p.Bucket,
			"entry": p.Entry, "entry_ts": p.EntryTS.Format(time.RFC3339Nano),
			"age_min": time.Since(p.EntryTS).Minutes(), "explore": p.Explore,
			"tp_bps": p.TPBps, "sl_bps": p.SLBps, "max_hold": p.MaxHold,
			"factors_json": p.FeatJSON,
			"mfe_bps": p.Exc.MfeBps, "mae_bps": p.Exc.MaeBps,
			"t_mfe_min": p.Exc.TMfeMin, "t_mae_min": p.Exc.TMaeMin,
		})
	}
	e.mu.Unlock()
	return map[string]any{
		"stats": stats, "patterns": patterns, "open": open,
		"gates": map[string]any{
			"min_n": st.SmilePromoteMinN, "min_hit": st.SmilePromoteHit,
			"expect_bps": st.SmilePromoteExpect, "cost_bps": st.SmileCostBps,
			"auto_promote": st.SmileAutoPromote,
		},
		"note_th": "Lab แยกคู่ → MLP เรียนฝั่ง+TP/SL/hold/risk+BE/trail/partial+veto/theme → baseline ต่อคู่ → promote แล้ว manage ไม้จริงได้",
	}
}

