package engine

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"smile/brain/internal/ml"
	"smile/brain/internal/store"
)

type signalFeatRow struct {
	Seq      int                `json:"seq"`
	TS       string             `json:"ts"`
	Symbol   string             `json:"symbol"`
	Side     string             `json:"side"`
	Strategy string             `json:"strategy"`
	Bucket   string             `json:"bucket"`
	Features map[string]float64 `json:"features"`
	Reasons  string             `json:"reasons"`
}

func (e *Engine) ingestClosedTrades() {
	path := e.cfg.Paths.TradeResultsFile()
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	offsetPath := e.cfg.Paths.TradeResultsOffsetFile()
	var offset int64
	if b, err := os.ReadFile(offsetPath); err == nil {
		fmt.Sscanf(string(b), "%d", &offset)
	}
	if offset > 0 {
		if _, err := f.Seek(offset, 0); err != nil {
			offset = 0
			_, _ = f.Seek(0, 0)
		}
	}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	learned := 0
	st := e.Settings()
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var tr store.TradeResult
		if json.Unmarshal([]byte(line), &tr) != nil || tr.Ticket <= 0 {
			continue
		}
		if e.database != nil && e.database.HasTradeTicket(tr.Ticket) {
			continue
		}
		if e.learnFromLiveTrade(tr, st) {
			learned++
		}
	}
	if off, err := f.Seek(0, 1); err == nil {
		_ = os.WriteFile(offsetPath, []byte(fmt.Sprintf("%d", off)), 0o644)
	}
	if learned > 0 {
		log.Printf("smile live-learn: ingested %d closed trades", learned)
		e.note = fmt.Sprintf("learned %d live closes", learned)
		// Retrain deep net after fresh live outcomes (lab-friendly batch).
		if st.SmileMLPEnabled {
			e.maybeTrainMLP(st)
		}
		e.maybeAutoPromote(st)
	}
}

func (e *Engine) learnFromLiveTrade(tr store.TradeResult, st Settings) bool {
	side := strings.ToLower(tr.Side)
	if side != "buy" && side != "sell" {
		return false
	}
	if tr.OpenPrice <= 0 || tr.ClosePrice <= 0 {
		return false
	}
	var moveBps float64
	if side == "buy" {
		moveBps = (tr.ClosePrice - tr.OpenPrice) / tr.OpenPrice * 10000
	} else {
		moveBps = (tr.OpenPrice - tr.ClosePrice) / tr.OpenPrice * 10000
	}
	// Prefer money P/L sign when available (includes swap/commission).
	win := tr.Profit > 0
	if tr.Profit == 0 {
		win = moveBps > st.SmileCostBps
	}
	netBps := moveBps - st.SmileCostBps

	feat, bucket, _ := e.resolveEntryContext(tr, side)
	holdMin := holdMinutes(tr.OpenTime, tr.CloseTime)
	feat.HoldMin = holdMin
	ex := e.takeTicketExcursion(tr.Ticket)
	// Fallback: at least seed from final move if we never tracked while open (restart).
	if ex.MfeBps == 0 && ex.MaeBps == 0 {
		UpdateExcursion(&ex, moveBps, holdMin)
	} else {
		UpdateExcursion(&ex, moveBps, holdMin)
	}
	applyExcursion(&feat, ex)
	featJSON := ml.MarshalFeatures(feat)
	sideTaken := side
	sideLabel := sideTaken
	if !win {
		sideLabel = opposite(sideTaken)
	}
	if bucket == "" {
		bucket = pairBucket(tr.Symbol, feat)
	} else {
		bucket = normalizePairBase(tr.Symbol, bucket)
	}
	learnBucket := bucket + "|" + sideLabel

	manualHint := e.consumeManualClose(tr.Ticket)
	exit := classifyExitReason(tr, manualHint)
	src := episodeSourceForExit(exit, win, holdMin)
	manual := exit == "manual" || exit == "flatten"

	if e.database != nil {
		_ = e.database.UpsertTrade(tr.Ticket, tr.Symbol, side, tr.Lots, tr.OpenPrice, tr.ClosePrice, tr.Profit,
			tr.OpenTime, tr.CloseTime, tr.Strategy, tr.Comment, featJSON)
		_ = e.database.InsertEpisode(tr.Symbol, sideTaken, sideLabel, win, netBps, learnBucket, featJSON, src)

		learnWin := true
		learnBps := netBps
		// Live losses weigh heavier; short-hold + manual discretionary weigh more for MLP.
		w := 1.0
		if manual {
			w = 1.55
		}
		if !win {
			w *= 1.35
			learnBps = -netBps
			if holdMin > 0 && holdMin < 5 {
				w *= 1.2
			}
		}
		_, _ = e.database.UpsertPatternLearn(learnBucket, sideLabel, featJSON, learnWin, learnBps*w)
		if !win {
			takenBucket := bucket + "|" + sideTaken
			_, _ = e.database.UpsertPatternLearn(takenBucket, sideTaken, featJSON, false, netBps*w)
			// Soft demote matching live pattern immediately on real loss.
			e.demoteLiveOnLoss(bucket, sideTaken, st)
		}
	}
	if e.model != nil {
		label := 1.0
		if !win {
			label = 0.0
		}
		lr := 0.04
		if manual {
			lr = 0.055
		}
		e.model.OnlineUpdateFor(ml.FamilyDirectional, feat, label, lr)
	}
	e.observeSymbolOutcome(tr.Symbol, win, netBps, holdMin, st)
	e.LogConsole("mlp", "ok", "live_learn "+src,
		fmt.Sprintf("%s %s pnl=%.2f bps=%.1f hold=%.1f mfe=%.1f mae=%.1f exit=%s",
			tr.Symbol, side, tr.Profit, netBps, holdMin, ex.MfeBps, ex.MaeBps, exit),
		tr.Symbol, map[string]any{
			"ticket": tr.Ticket, "exit": exit, "source": src, "win": win, "manual": manual,
			"mfe_bps": ex.MfeBps, "mae_bps": ex.MaeBps, "t_mfe_min": ex.TMfeMin, "t_mae_min": ex.TMaeMin,
		})
	return true
}

func holdMinutes(openTime, closeTime string) float64 {
	o := parseLooseTime(openTime)
	c := parseLooseTime(closeTime)
	if o.IsZero() || c.IsZero() {
		return 0
	}
	m := c.Sub(o).Minutes()
	if m < 0 {
		return 0
	}
	if m > 24*60 {
		return 24 * 60
	}
	return m
}

func (e *Engine) demoteLiveOnLoss(baseBucket, side string, st Settings) {
	if e.database == nil || baseBucket == "" {
		return
	}
	cands := []string{baseBucket + "|" + side, baseBucket}
	for _, b := range cands {
		p, err := e.database.GetPattern(b)
		if err != nil || p == nil {
			continue
		}
		if p.Status != "live" && p.Status != "candidate" {
			continue
		}
		// Demote if clearly weak after the loss update, or always soft-demote live after real loss.
		if p.Hit < st.SmilePromoteHit || p.ExpectBps < st.SmileCostBps || p.Status == "live" {
			_ = e.database.SetPatternStatus(p.Bucket, "lab", "auto demote after live loss")
			log.Printf("smile live-learn: demoted %s after live loss (hit=%.2f exp=%.2f)", p.Bucket, p.Hit, p.ExpectBps)
		}
	}
}

func (e *Engine) resolveEntryContext(tr store.TradeResult, side string) (ml.Features, string, string) {
	if row := e.findSignalFeatures(tr.Symbol, side, tr.Strategy, tr.OpenTime); row != nil {
		feat := ml.FromMap(row.Features)
		bucket := row.Bucket
		if bucket == "" {
			bucket = pairBucket(tr.Symbol, feat)
		} else {
			bucket = normalizePairBase(tr.Symbol, bucket)
		}
		return feat, bucket, ml.MarshalFeatures(feat)
	}
	// Fallback: current market snapshot features (weaker, but still learns direction outcome).
	v := e.mem.View()
	hour := float64(time.Now().UTC().Hour())
	for _, s := range v.Market.Symbols {
		if s.Symbol == tr.Symbol {
			feat := featuresFromTick(s, hour)
			return feat, pairBucket(tr.Symbol, feat), ml.MarshalFeatures(feat)
		}
	}
	feat := ml.Features{}
	return feat, pairBucket(tr.Symbol, feat), ml.MarshalFeatures(feat)
}

func (e *Engine) findSignalFeatures(symbol, side, strategy, openTime string) *signalFeatRow {
	path := e.cfg.Paths.SignalFeaturesFile()
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var best *signalFeatRow
	openTS := parseLooseTime(openTime)
	for sc.Scan() {
		var row signalFeatRow
		if json.Unmarshal(sc.Bytes(), &row) != nil {
			continue
		}
		if !strings.EqualFold(row.Symbol, symbol) {
			continue
		}
		if side != "" && row.Side != "" && !strings.EqualFold(row.Side, side) && row.Side != "paper" {
			continue
		}
		if strategy != "" && row.Strategy != "" {
			if !strings.Contains(strings.ToLower(strategy), "smile") &&
				!strings.EqualFold(row.Strategy, strategy) &&
				!strings.Contains(strings.ToLower(row.Strategy), strings.ToLower(strategy)) {
				// still allow match by symbol/side/time
			}
		}
		rowCopy := row
		if openTS.IsZero() {
			best = &rowCopy
			continue
		}
		rowTS := parseLooseTime(row.TS)
		if rowTS.IsZero() {
			best = &rowCopy
			continue
		}
		// Prefer signal just before open (within 30 minutes).
		delta := openTS.Sub(rowTS)
		if delta < 0 {
			delta = -delta
		}
		if delta <= 30*time.Minute {
			best = &rowCopy
		} else if best == nil {
			best = &rowCopy
		}
	}
	return best
}

func parseLooseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339, time.RFC3339Nano,
		"2006.01.02 15:04:05", "2006-01-02 15:04:05", "2006.01.02 15:04",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}
