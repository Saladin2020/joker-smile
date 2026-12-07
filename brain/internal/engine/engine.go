package engine

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"smile/brain/internal/db"
	"smile/brain/internal/ml"
	"smile/brain/internal/news"
	"smile/brain/internal/store"
)

type Config struct {
	Paths       store.Paths
	ProjectRoot string
	EvalEvery   time.Duration
	AllowTrade  bool
}

type Engine struct {
	cfg        Config
	mem        *store.Memory
	model      *ml.StubModel
	modelPath  string
	mlp        *ml.MLP
	mlpPath    string
	database   *db.DB
	settings   settingsStore
	rng        *rand.Rand

	mu       sync.Mutex
	stopCh   chan struct{}
	wg       sync.WaitGroup
	activity Activity
	seqSeed  int
	evalN    int
	labOpen       []labPos
	lastFire      map[string]time.Time
	note          string
	historySeeded bool
	mlpTraining   bool
	managed       map[int]*ticketManage
	lastNewsFetch time.Time
	newsFetching  bool
	btRunning     bool
	btReport      *BacktestReport
	trainMu       sync.Mutex // separate from e.mu — avoids deadlock with MLP.Train
	console       []ConsoleEvent
	consoleSeq    int64
	manualTickets map[int]time.Time // dashboard / discretionary closes awaiting ingest
	manualFlatten time.Time         // close-all issued recently
}

type labPos struct {
	ID       string
	Symbol   string
	Side     string
	Entry    float64
	EntryTS  time.Time
	TPBps    float64
	SLBps    float64
	MaxHold  float64
	Bucket   string
	Factors  ml.Features
	FeatJSON string
	Explore  bool
	Exc      Excursion
}

type Activity struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Light  string `json:"light"` // ok|warn|busy|idle
	Pct    int    `json:"pct,omitempty"`
}

func New(cfg Config, mem *store.Memory, model *ml.StubModel) *Engine {
	return &Engine{
		cfg:      cfg,
		mem:      mem,
		model:    model,
		mlp:      ml.NewMLP(time.Now().UnixNano()),
		rng:      rand.New(rand.NewSource(time.Now().UnixNano())),
		stopCh:   make(chan struct{}),
		lastFire:      map[string]time.Time{},
		managed:       map[int]*ticketManage{},
		manualTickets: map[int]time.Time{},
		settings:      settingsStore{cur: DefaultSettings()},
		activity:      Activity{Label: "boot", Detail: "starting", Light: "busy"},
	}
}

func (e *Engine) SetDB(d *db.DB)         { e.database = d }
func (e *Engine) SetModelPath(p string)  { e.modelPath = p }
func (e *Engine) SetMLPPath(p string)    { e.mlpPath = p }
func (e *Engine) Memory() *store.Memory  { return e.mem }
func (e *Engine) Model() *ml.StubModel   { return e.model }
func (e *Engine) MLP() *ml.MLP           { return e.mlp }
func (e *Engine) DB() *db.DB             { return e.database }

func (e *Engine) Start() {
	if e.database != nil {
		if n, err := e.database.PurgeLegacyPatterns(); err == nil && n > 0 {
			log.Printf("smile: purged %d legacy patterns (no symbol prefix)", n)
		}
	}
	n := e.restoreLabOpen()
	if n > 0 {
		e.setActivity("restore", fmt.Sprintf("restored %d lab open", n), "busy", 0)
		log.Printf("smile: restored %d lab open from sqlite", n)
	} else {
		e.setActivity("idle", "waiting market", "idle", 0)
	}
	e.LogConsole("system", "ok", "brain_start", "Smile Brain online · console ready", "", map[string]any{
		"eval_every": e.cfg.EvalEvery.String(), "allow_trade": e.cfg.AllowTrade,
	})
	e.wg.Add(1)
	go e.loop()
}

func (e *Engine) Stop() {
	close(e.stopCh)
	e.wg.Wait()
	e.mu.Lock()
	e.persistLabOpenLocked()
	e.mu.Unlock()
	if e.model != nil && e.modelPath != "" {
		_ = e.model.Save(e.modelPath)
	}
	if e.mlp != nil && e.mlpPath != "" {
		_ = e.mlp.Save(e.mlpPath)
	}
}

func (e *Engine) setActivity(label, detail, light string, pct int) {
	e.mu.Lock()
	prev := e.activity
	e.activity = Activity{Label: label, Detail: detail, Light: light, Pct: pct}
	// Skip noisy eval heartbeat; log state changes + important jobs.
	skipLog := label == "eval" || (label == "idle" && prev.Label == "idle" && prev.Detail == detail)
	if !skipLog {
		meta := map[string]any{}
		if pct > 0 {
			meta["pct"] = pct
		}
		kind := "activity"
		switch label {
		case "mlp_train":
			kind = "mlp"
		case "signal", "backtest", "halt", "restore":
			kind = label
		}
		e.pushConsoleLocked(kind, levelFromLight(light), label, detail, "", meta)
	}
	e.mu.Unlock()
}

func (e *Engine) Activity() Activity {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.activity
}

func (e *Engine) loop() {
	defer e.wg.Done()
	t := time.NewTicker(e.cfg.EvalEvery)
	defer t.Stop()
	for {
		select {
		case <-e.stopCh:
			return
		case <-t.C:
			e.tick()
		}
	}
}

func (e *Engine) tick() {
	e.setActivity("eval", "reading market", "busy", 10)
	st := e.Settings()
	e.writeEASettings()
	e.maybeSeedHistory()

	marketPath := e.cfg.Paths.MarketFile()
	statusPath := e.cfg.Paths.StatusFile()
	var market store.MarketSnapshot
	var status store.EAStatus
	if err := store.ReadJSONFile(marketPath, &market); err == nil {
		e.mem.SetMarket(market)
		e.mem.PushMarketReturns(market, 400, nil)
	}
	if err := store.ReadJSONFile(statusPath, &status); err == nil {
		e.mem.SetStatus(status)
	}

	e.maybeRefreshNews(st)
	// Track floating MFE/MAE on live smile tickets before ingest closes them.
	e.trackLiveExcursions(market)
	e.ingestClosedTrades()
	e.updateLabPositions(st)
	e.maybeAutoPromote(st)

	e.evalN++
	if st.SmileMLPEnabled && st.SmileMLPTrainEveryN > 0 && e.evalN%st.SmileMLPTrainEveryN == 0 {
		e.maybeTrainMLP(st)
	}
	if st.SmilePruneEveryN > 0 && e.evalN%st.SmilePruneEveryN == 0 && e.database != nil {
		_ = e.database.Prune(st.SmileMaxEpisodes, st.SmileMaxDecisions)
	}
	if e.evalN%20 == 0 && market.Equity > 0 && e.database != nil {
		_ = e.database.InsertEquity(market.Equity, market.Balance, market.OpenTrades)
	}

	if !st.SmileEnabled {
		e.setActivity("idle", "smile disabled", "idle", 0)
		e.emitSkip("smile_off", "Smile disabled in settings", nil)
		return
	}
	if market.HaltedDaily {
		e.setActivity("halt", "daily loss halt", "warn", 0)
		e.emitSkip("halt", "EA daily halt", nil)
		return
	}

	sig, why := e.decide(st, market)
	if sig == nil {
		e.setActivity("idle", why, "idle", 0)
		e.note = why
		return
	}
	e.emitSignal(*sig)
	e.setActivity("signal", sig.Action+" "+sig.Symbol+" "+sig.Strategy, "ok", 100)
}

func (e *Engine) writeEASettings() {
	st := e.Settings()
	payload := map[string]any{
		"min_ml_confidence":     st.MinMLConfidence,
		"ea_min_confidence":     st.EAMinConfidence,
		"ea_max_spread_points":  st.EAMaxSpreadPoints,
		"ea_risk_percent":       st.EARiskPercent,
		"ea_max_daily_loss_pct": st.EAMaxDailyLossPct,
		"ea_max_heat_pct":       st.EAMaxHeatPct,
		"ea_max_hold_min":       st.EAMaxHoldMin,
		"allow_trading":         boolToInt(st.AllowTrading),
		"allow_test_trade":      boolToInt(st.AllowTestTrade),
		"paper_mode":            st.PaperMode,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	_ = atomicWrite(filepath.Join(e.cfg.Paths.DataDir, "settings.json"), b)
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func atomicWrite(path string, b []byte) error {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (e *Engine) emitSkip(strategy, reasons string, explain []string) {
	sig := store.Signal{
		Seq: e.mem.NextSeq(), TS: time.Now().Format(time.RFC3339),
		Action: "skip", Strategy: strategy, Reasons: reasons, Explain: explain,
	}
	e.mem.SetSignal(sig)
	_ = store.WriteJSONFile(e.cfg.Paths.SignalFile(), sig)
	if e.database != nil {
		_ = e.database.InsertDecision(sig.TS, "eval", strategy, "", 0, "skip", reasons, explain)
	}
	meta := map[string]any{"strategy": strategy}
	if len(explain) > 0 {
		meta["explain"] = explain
	}
	e.LogConsole("skip", "idle", strategy, reasons, "", meta)
}

func (e *Engine) emitSignal(sig store.Signal) {
	if sig.Seq == 0 {
		sig.Seq = e.mem.NextSeq()
	}
	if sig.TS == "" {
		sig.TS = time.Now().Format(time.RFC3339)
	}
	intendedSide := sig.Action
	st := e.Settings()
	if st.PaperMode && (sig.Action == "buy" || sig.Action == "sell") {
		// EA treats paper as shadow-only (no OrderSend).
		sig.Action = "paper"
	}
	if !e.cfg.AllowTrade && (sig.Action == "buy" || sig.Action == "sell") {
		sig.Action = "skip"
		sig.Reasons = "allow_trade=false"
	}
	e.mem.SetSignal(sig)
	if err := store.WriteJSONFile(e.cfg.Paths.SignalFile(), sig); err != nil {
		log.Printf("signal write: %v", err)
	}
	_ = store.AppendJSONL(e.cfg.Paths.BrainDecisionsFile(), sig)
	// Keep entry features so live closes can learn the same context later.
	if sig.Symbol != "" && (intendedSide == "buy" || intendedSide == "sell") && sig.Action != "skip" {
		bucket := extractBucket(sig.Explain)
		_ = store.AppendJSONL(e.cfg.Paths.SignalFeaturesFile(), map[string]any{
			"seq": sig.Seq, "ts": sig.TS, "symbol": sig.Symbol, "side": intendedSide,
			"strategy": sig.Strategy, "bucket": bucket, "features": sig.MLFeatures,
			"confidence": sig.Confidence, "reasons": sig.Reasons,
		})
	}
	if e.database != nil {
		_ = e.database.InsertDecision(sig.TS, "signal", sig.Strategy, sig.Symbol, sig.Confidence, sig.Action, sig.Reasons, sig.Explain)
	}
	level := "ok"
	if sig.Action == "skip" {
		level = "warn"
	} else if sig.Action == "paper" {
		level = "info"
	}
	title := sig.Action
	if sig.Strategy != "" {
		title = sig.Action + " · " + sig.Strategy
	}
	meta := map[string]any{
		"seq": sig.Seq, "confidence": sig.Confidence,
		"sl": sig.SLPoints, "tp": sig.TPPoints, "hold": sig.MaxHoldMinutes,
	}
	if len(sig.Explain) > 0 {
		meta["explain"] = sig.Explain
	}
	e.LogConsole("signal", level, title, sig.Reasons, sig.Symbol, meta)
}

func extractBucket(explain []string) string {
	for _, x := range explain {
		if strings.HasPrefix(x, "bucket=") {
			return strings.TrimPrefix(x, "bucket=")
		}
	}
	for _, x := range explain {
		if strings.HasPrefix(x, "r") && strings.Contains(x, "_m") && strings.Contains(x, "_a") {
			return x
		}
	}
	// live reasons often: "pattern r0_...|buy hit=..."
	for _, x := range explain {
		if strings.Contains(x, "|buy") || strings.Contains(x, "|sell") {
			parts := strings.Split(x, " ")
			for _, p := range parts {
				if strings.Contains(p, "|") && strings.HasPrefix(p, "r") {
					return strings.Split(p, "|")[0]
				}
			}
		}
	}
	return ""
}

func (e *Engine) Health() map[string]any {
	v := e.mem.View()
	st := e.Settings()
	stats := map[string]any{}
	if e.database != nil {
		stats = e.database.EpisodeStats()
	}
	e.mu.Lock()
	labN := len(e.labOpen)
	note := e.note
	act := e.activity
	e.mu.Unlock()
	mlpInfo := map[string]any{}
	if e.mlp != nil {
		info := e.mlp.Info()
		mlpInfo = map[string]any{
			"ready": info.Ready, "samples": info.Samples, "epochs": info.Epochs,
			"loss": info.LastLoss, "acc": info.LastAcc, "trained_at": info.TrainedAt,
			"arch": info.Arch, "enabled": st.SmileMLPEnabled,
			"gate_live": st.SmileMLPGateLive, "min_conf": st.SmileMLPMinConf,
			"explore_bias": st.SmileMLPExploreBias,
			"adapt_params": st.SmileMLPAdaptParams,
			"manage":       st.SmileManageEnabled,
			"hard_veto":    st.SmileHardVeto,
			"theme_max":    st.SmileThemeMax,
			"pair_base":    st.SmileUsePairBase,
		}
	}
	newsInfo := map[string]any{
		"events": news.Count(), "path": news.LoadedPath(),
		"auto_fetch": st.SmileNewsAutoFetch, "hard_veto": st.SmileHardVeto,
		"news_veto": st.SmileNewsVeto,
	}
	return map[string]any{
		"ok":          true,
		"name":        "joker-smile",
		"paper_mode":  st.PaperMode,
		"equity":      v.Market.Equity,
		"balance":     v.Market.Balance,
		"heat_pct":    v.Market.HeatPct,
		"open_trades": v.Market.OpenTrades,
		"ea_state":    v.Status.State,
		"ea_message":  v.Status.Message,
		"lab_open":    labN,
		"note":        note,
		"activity":    act,
		"smile":       stats,
		"mlp":         mlpInfo,
		"news":        newsInfo,
		"backtest":    e.BacktestStatus(),
		"allow_trade": e.cfg.AllowTrade,
		"ipc":         e.cfg.Paths.DataDir,
	}
}

func (e *Engine) StatusBundle() map[string]any {
	h := e.Health()
	v := e.mem.View()
	m := v.Market
	h["market"] = map[string]any{
		"ts": m.TS, "server_time": m.ServerTime, "equity": m.Equity, "balance": m.Balance,
		"heat_pct": m.HeatPct, "open_trades": m.OpenTrades, "halted_daily": m.HaltedDaily,
		"symbols": m.Symbols, "positions": e.decoratePositions(m.Positions),
	}
	h["last_signal"] = v.LastSignal
	h["settings"] = e.Settings()
	h["manage_adjust"] = e.ManageAdjustSnapshot()
	return h
}

func (e *Engine) maybeSeedHistory() {
	if e.historySeeded && e.mem.ReturnsCount() > 20 {
		return
	}
	var hist store.HistoryPayload
	if err := store.ReadJSONFile(e.cfg.Paths.HistoryFile(), &hist); err != nil {
		return
	}
	n := e.mem.SeedReturnsFromHistory(hist, 400, nil)
	if n > 0 {
		e.historySeeded = true
		log.Printf("smile: seeded history series=%d bars≈%d", n, hist.Bars)
	}
}

// SymbolDetail builds a dashboard popup payload for one pair.
func (e *Engine) SymbolDetail(symbol string) map[string]any {
	v := e.mem.View()
	st := e.Settings()
	var tick *store.SymbolTick
	for i := range v.Market.Symbols {
		if v.Market.Symbols[i].Symbol == symbol {
			t := v.Market.Symbols[i]
			tick = &t
			break
		}
	}
	closes := e.mem.GetCloses(symbol)
	rets := e.mem.GetReturnSeries(symbol)
	e.mu.Lock()
	lab := []map[string]any{}
	for _, p := range e.labOpen {
		if p.Symbol != symbol {
			continue
		}
		mid := 0.0
		if tick != nil {
			mid = (tick.Bid + tick.Ask) / 2
			if mid <= 0 {
				mid = tick.Bid
			}
		}
		moveBps := 0.0
		if mid > 0 && p.Entry > 0 {
			if p.Side == "buy" {
				moveBps = (mid - p.Entry) / p.Entry * 10000
			} else {
				moveBps = (p.Entry - mid) / p.Entry * 10000
			}
		}
		lab = append(lab, map[string]any{
			"id": p.ID, "side": p.Side, "entry": p.Entry, "bucket": p.Bucket,
			"age_min": time.Since(p.EntryTS).Minutes(), "explore": p.Explore,
			"tp_bps": p.TPBps, "sl_bps": p.SLBps, "max_hold": p.MaxHold,
			"move_bps": moveBps, "entry_ts": p.EntryTS.Format(time.RFC3339),
			"mfe_bps": p.Exc.MfeBps, "mae_bps": p.Exc.MaeBps,
			"t_mfe_min": p.Exc.TMfeMin, "t_mae_min": p.Exc.TMaeMin,
		})
	}
	e.mu.Unlock()
	filtered := []store.Position{}
	for _, p := range v.Market.Positions {
		if p.Symbol == symbol {
			filtered = append(filtered, p)
		}
	}
	pos := e.decoratePositions(filtered)
	feat := map[string]any{}
	bucket := ""
	if tick != nil {
		f := featuresFromTick(*tick, float64(time.Now().UTC().Hour()))
		for k, v := range ml.ToMap(f) {
			feat[k] = v
		}
		bucket = pairBucket(symbol, f)
	}
	return map[string]any{
		"symbol": symbol, "tick": tick, "closes": closes, "returns": rets,
		"lab_open": lab, "positions": pos,
		"features": feat, "bucket": bucket,
		"settings": map[string]any{
			"tp_bps": st.SmileTPBps, "sl_bps": st.SmileSLBps, "max_hold": st.SmileMaxHoldMin,
			"paper_mode": st.PaperMode,
		},
		"ea": map[string]any{"state": v.Status.State, "message": v.Status.Message},
		"market_ts": v.Market.TS,
	}
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}
