package engine

import (
	"encoding/json"
	"os"
	"sync"
)

type Settings struct {
	PaperMode bool `json:"paper_mode"`

	MinMLConfidence   float64 `json:"min_ml_confidence"`
	EAMinConfidence   float64 `json:"ea_min_confidence"`
	EAMaxSpreadPoints float64 `json:"ea_max_spread_points"`
	EARiskPercent     float64 `json:"ea_risk_percent"`
	EAMaxDailyLossPct float64 `json:"ea_max_daily_loss_pct"`
	EAMaxHeatPct      float64 `json:"ea_max_heat_pct"`
	EAMaxHoldMin      int     `json:"ea_max_hold_min"`
	AllowTrading      bool    `json:"allow_trading"`
	AllowTestTrade    bool    `json:"allow_test_trade"`

	// Smile explore / promote
	SmileEnabled       bool    `json:"smile_enabled"`
	SmileExploreRate   float64 `json:"smile_explore_rate"` // 0..1 chance per eval when idle
	SmileExploreOnly   bool    `json:"smile_explore_only"` // force explore (ignore live match)
	SmileTPBps         float64 `json:"smile_tp_bps"`
	SmileSLBps         float64 `json:"smile_sl_bps"`
	SmileMaxHoldMin    float64 `json:"smile_max_hold_min"`
	SmileCostBps       float64 `json:"smile_cost_bps"`
	SmilePromoteMinN   int     `json:"smile_promote_min_n"`
	SmilePromoteHit    float64 `json:"smile_promote_hit"`
	SmilePromoteExpect float64 `json:"smile_promote_expect_bps"`
	SmileLiveMaxOpen   int     `json:"smile_live_max_open"`
	SmileSLPoints      int     `json:"smile_sl_points"`
	SmileTPPoints      int     `json:"smile_tp_points"`
	SmileRiskScale     float64 `json:"smile_risk_scale"`
	SmileExploreScale  float64 `json:"smile_explore_scale"` // lot scale for explore lab→EA paper/live explore
	SmileAutoPromote   bool    `json:"smile_auto_promote"`
	SmilePruneEveryN   int     `json:"smile_prune_every_n"`
	SmileMaxEpisodes   int     `json:"smile_max_episodes"`
	SmileMaxDecisions  int     `json:"smile_max_decisions"`

	// Deep MLP (lab batch learner — not realtime-critical)
	SmileMLPEnabled     bool    `json:"smile_mlp_enabled"`
	SmileMLPMinConf     float64 `json:"smile_mlp_min_conf"`
	SmileMLPTrainEveryN int     `json:"smile_mlp_train_every_n"`
	SmileMLPEpochs      int     `json:"smile_mlp_epochs"`
	SmileMLPExploreBias float64 `json:"smile_mlp_explore_bias"` // 0=random, 1=always follow MLP when ready
	SmileMLPGateLive    bool    `json:"smile_mlp_gate_live"`    // require MLP agree on live pattern
	SmileMLPAdaptParams bool    `json:"smile_mlp_adapt_params"` // MLP adjusts TP/SL/hold/risk/manage/veto

	// Manage + hard gates (thresholds also trained via MLP policy head)
	SmileManageEnabled  bool    `json:"smile_manage_enabled"`
	SmileTrailEnabled   bool    `json:"smile_trail_enabled"`
	SmilePartialEnabled bool    `json:"smile_partial_enabled"`
	SmileHardVeto       bool    `json:"smile_hard_veto"`
	SmileNewsVeto       float64 `json:"smile_news_veto"`        // news_near >= → block
	SmileSpreadVetoMul  float64 `json:"smile_spread_veto_mul"`  // × ea_max_spread_points
	SmileThemeMax       int     `json:"smile_theme_max"`        // max open shares of same currency
	SmileUsePairBase    bool    `json:"smile_use_pair_base"`    // learned per-symbol TP/SL/hold
	SmileNewsAutoFetch  bool    `json:"smile_news_auto_fetch"`  // pull FF calendar periodically
	SmileNewsFetchHours int     `json:"smile_news_fetch_hours"` // refresh interval hours
}

func DefaultSettings() Settings {
	return Settings{
		PaperMode:          true,
		MinMLConfidence:    0.55,
		EAMinConfidence:    0.55,
		EAMaxSpreadPoints:  40,
		EARiskPercent:      0.35,
		EAMaxDailyLossPct:  2.0,
		EAMaxHeatPct:       5.0,
		EAMaxHoldMin:       180,
		AllowTrading:       true,
		AllowTestTrade:     true,
		SmileEnabled:       true,
		SmileExploreRate:   0.35,
		SmileExploreOnly:   false,
		SmileTPBps:         18,
		SmileSLBps:         14,
		SmileMaxHoldMin:    90,
		SmileCostBps:       2.5,
		SmilePromoteMinN:   40,
		SmilePromoteHit:    0.55,
		SmilePromoteExpect: 0,
		SmileLiveMaxOpen:   3,
		SmileSLPoints:      300,
		SmileTPPoints:      450,
		SmileRiskScale:     0.6,
		SmileExploreScale:  0.35,
		SmileAutoPromote:   true,
		SmilePruneEveryN:   50,
		SmileMaxEpisodes:   15000,
		SmileMaxDecisions:  5000,
		SmileMLPEnabled:     true,
		SmileMLPMinConf:     0.55,
		SmileMLPTrainEveryN: 25,
		SmileMLPEpochs:      12,
		SmileMLPExploreBias: 0.55,
		SmileMLPGateLive:    true,
		SmileMLPAdaptParams: true,
		SmileManageEnabled:  true,
		SmileTrailEnabled:   true,
		SmilePartialEnabled: true,
		SmileHardVeto:       true,
		SmileNewsVeto:       0.72,
		SmileSpreadVetoMul:  1.0,
		SmileThemeMax:       2,
		SmileUsePairBase:    true,
		SmileNewsAutoFetch:  true,
		SmileNewsFetchHours: 6,
	}
}

type settingsStore struct {
	mu   sync.RWMutex
	path string
	cur  Settings
}

func (e *Engine) LoadSettingsFile(path string) error {
	e.settings.mu.Lock()
	defer e.settings.mu.Unlock()
	e.settings.path = path
	e.settings.cur = DefaultSettings()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return e.saveSettingsLocked()
		}
		return err
	}
	if err := json.Unmarshal(b, &e.settings.cur); err != nil {
		return err
	}
	return nil
}

func (e *Engine) Settings() Settings {
	e.settings.mu.RLock()
	defer e.settings.mu.RUnlock()
	return e.settings.cur
}

func (e *Engine) PatchSettings(patch map[string]any) (Settings, error) {
	e.settings.mu.Lock()
	defer e.settings.mu.Unlock()
	raw, _ := json.Marshal(e.settings.cur)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for k, v := range patch {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	var next Settings
	if err := json.Unmarshal(b, &next); err != nil {
		return e.settings.cur, err
	}
	e.settings.cur = next
	if err := e.saveSettingsLocked(); err != nil {
		return e.settings.cur, err
	}
	e.writeEASettings()
	return e.settings.cur, nil
}

func (e *Engine) saveSettingsLocked() error {
	if e.settings.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(e.settings.cur, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(e.settings.path, b, 0o644)
}
