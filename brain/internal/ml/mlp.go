package ml

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	mlpInput   = 16
	mlpHidden  = 48
	mlpHidden2 = 24
	mlpOut     = 2  // buy, sell
	mlpParams  = 12 // entry + manage + veto + theme
)

// MLP: side softmax + multi-head trade policy (all trainable from episodes).
type MLP struct {
	mu sync.RWMutex

	W1, W2, W3, W4 [][]float64
	B1, B2, B3, B4 []float64

	Epochs    int
	Samples   int
	LastLoss  float64
	LastAcc   float64
	TrainedAt string
	Version   int
}

type MLPInfo struct {
	Ready     bool    `json:"ready"`
	Samples   int     `json:"samples"`
	Epochs    int     `json:"epochs_done"`
	LastLoss  float64 `json:"last_loss"`
	LastAcc   float64 `json:"last_acc"`
	TrainedAt string  `json:"trained_at"`
	Version   int     `json:"version"`
	Arch      string  `json:"arch"`
}

// TradeParams — entry sizing + manage + hard gates (multipliers / absolute policy).
type TradeParams struct {
	TPMul           float64 `json:"tp_mul"`
	SLMul           float64 `json:"sl_mul"`
	HoldMul         float64 `json:"hold_mul"`
	RiskMul         float64 `json:"risk_mul"`
	BEBps           float64 `json:"be_bps"`
	TrailActivateBps float64 `json:"trail_activate_bps"`
	TrailDistMul    float64 `json:"trail_dist_mul"`
	PartialBps      float64 `json:"partial_bps"`
	PartialPct      float64 `json:"partial_pct"`
	NewsVeto        float64 `json:"news_veto"`
	SpreadVetoMul   float64 `json:"spread_veto_mul"`
	ThemeMax        float64 `json:"theme_max"`
}

type EpisodeSample struct {
	Features  Features
	Side      string
	Weight    float64
	ProfitBps float64
	Win       bool
	Source    string // lab|backtest|live_manual_*|live_manage_*|…
	Manual    bool   // discretionary close without auto reason
}

func NewMLP(seed int64) *MLP {
	r := rand.New(rand.NewSource(seed))
	m := &MLP{Version: 4}
	m.W1 = randMat(r, mlpHidden, mlpInput, 1/math.Sqrt(mlpInput))
	m.B1 = make([]float64, mlpHidden)
	m.W2 = randMat(r, mlpHidden2, mlpHidden, 1/math.Sqrt(mlpHidden))
	m.B2 = make([]float64, mlpHidden2)
	m.W3 = randMat(r, mlpOut, mlpHidden2, 1/math.Sqrt(mlpHidden2))
	m.B3 = make([]float64, mlpOut)
	m.W4 = randMat(r, mlpParams, mlpHidden2, 1/math.Sqrt(mlpHidden2))
	m.B4 = make([]float64, mlpParams)
	return m
}

func randMat(r *rand.Rand, rows, cols int, scale float64) [][]float64 {
	m := make([][]float64, rows)
	for i := 0; i < rows; i++ {
		m[i] = make([]float64, cols)
		for j := 0; j < cols; j++ {
			m[i][j] = (r.Float64()*2 - 1) * scale
		}
	}
	return m
}

func FeatureVector(f Features) []float64 {
	return []float64{
		f.Ret * 100, f.Momentum, f.RangePos, f.RSI, f.Sto, f.MacdH, f.AtrBps,
		f.Spread / 40, f.SessionH, f.HoldCost, f.NewsNear, f.Surprise,
		f.ZScore, f.CorrBreak, f.ArbBps / 10, clamp01(f.HoldMin / 90.0),
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func relu(x float64) float64 {
	if x > 0 {
		return x
	}
	return 0
}

func softmax2(a, b float64) (float64, float64) {
	m := a
	if b > m {
		m = b
	}
	ea := math.Exp(a - m)
	eb := math.Exp(b - m)
	s := ea + eb
	if s <= 0 {
		return 0.5, 0.5
	}
	return ea / s, eb / s
}

func rawToParams(raw []float64) TradeParams {
	for len(raw) < mlpParams {
		raw = append(raw, 0.5)
	}
	return TradeParams{
		TPMul:            0.55 + raw[0]*1.15,
		SLMul:            0.55 + raw[1]*0.95,
		HoldMul:          0.40 + raw[2]*1.20,
		RiskMul:          0.35 + raw[3]*0.95,
		BEBps:            4 + raw[4]*16,             // 4..20
		TrailActivateBps: 6 + raw[5]*24,             // 6..30
		TrailDistMul:     0.30 + raw[6]*0.70,        // 0.3..1.0 of SL distance
		PartialBps:       8 + raw[7]*32,             // 8..40
		PartialPct:       0.25 + raw[8]*0.50,        // 0.25..0.75
		NewsVeto:         0.35 + raw[9]*0.55,        // 0.35..0.90
		SpreadVetoMul:    0.55 + raw[10]*0.90,       // 0.55..1.45 × max spread
		ThemeMax:         1 + raw[11]*3,             // 1..4
	}
}

// ParamTargets — soft labels so every policy head learns from closed episodes.
func ParamTargets(s EpisodeSample) []float64 {
	holdNorm := clamp01(s.Features.HoldMin / 90.0)
	atr := clamp01(s.Features.AtrBps / 2.0)
	spread := clamp01(s.Features.Spread / 40.0)
	news := clamp01(s.Features.NewsNear)
	t := make([]float64, mlpParams)
	mfe := math.Max(0, s.Features.MfeBps)
	mae := math.Max(0, s.Features.MaeBps)
	giveback := 0.0
	if mfe > 1 {
		giveback = clamp01((mfe - math.Max(0, s.ProfitBps)) / mfe)
	}
	if s.Win {
		t[0] = clamp01(0.45 + math.Min(0.45, math.Abs(s.ProfitBps)/45)) // tp
		t[1] = clamp01(0.50 + 0.25*holdNorm + 0.15*atr)                 // sl
		t[2] = clamp01(0.30 + 0.55*holdNorm)                            // hold
		t[3] = clamp01(0.55 + math.Min(0.35, math.Abs(s.ProfitBps)/55) - 0.15*news - 0.10*spread)
		// manage: won → bank earlier if quick win; trail if long hold
		t[4] = clamp01(0.35 + 0.25*(1-holdNorm)) // BE sooner on quick wins
		t[5] = clamp01(0.40 + 0.35*holdNorm)     // trail activate
		t[6] = clamp01(0.45 + 0.20*atr)
		t[7] = clamp01(0.35 + 0.30*(1-holdNorm) + 0.15*math.Min(1, math.Abs(s.ProfitBps)/30))
		t[8] = clamp01(0.45 + 0.20*math.Min(1, math.Abs(s.ProfitBps)/40))
		t[9] = clamp01(0.55 + 0.25*news) // allow a bit more news if still won
		t[10] = clamp01(0.55 + 0.20*spread)
		t[11] = clamp01(0.55 + 0.15*math.Min(1, math.Abs(s.ProfitBps)/35))
		// Excursion: big MFE then giveback → bank/trail earlier next time.
		if mfe > 0 {
			t[4] = clamp01(t[4] - 0.10*giveback - 0.05*clamp01(mfe/25))
			t[5] = clamp01(t[5] - 0.12*giveback)
			t[7] = clamp01(t[7] - 0.14*giveback - 0.06*clamp01(mfe/30))
			t[8] = clamp01(math.Max(0.20, t[8]-0.10*giveback))
			if s.Features.TMfeMin > 0 && s.Features.TMfeMin < s.Features.HoldMin {
				t[2] = clamp01(0.25 + 0.55*clamp01(s.Features.TMfeMin/90.0))
			}
		}
		if mae > 8 {
			t[1] = clamp01(t[1] + 0.08*clamp01(mae/25)) // survived drawdown → allow wider SL
		}
		if s.Manual {
			// Human banked without auto reason — prefer this hold / earlier partial.
			t[2] = clamp01(0.25 + 0.70*holdNorm)
			t[4] = clamp01(t[4] - 0.08)
			t[7] = clamp01(t[7] - 0.08)
			t[8] = clamp01(math.Max(0.22, t[8]-0.06))
		}
		return t
	}
	t[0] = clamp01(0.30 + 0.10*atr)
	t[1] = clamp01(0.45 + 0.30*holdNorm + 0.15*atr)
	t[2] = clamp01(math.Max(0.22, holdNorm*0.85))
	t[3] = clamp01(0.28 - 0.08*news)
	t[4] = clamp01(0.55 + 0.20*holdNorm) // BE later after losses (avoid premature)
	t[5] = clamp01(0.55 + 0.20*atr)
	t[6] = clamp01(0.40 + 0.25*atr)
	t[7] = clamp01(0.50 + 0.15*atr) // partial earlier next time in similar regime
	t[8] = 0.55
	t[9] = clamp01(0.25 + 0.55*news)   // stricter news veto after loss near news
	t[10] = clamp01(0.25 + 0.50*spread) // stricter spread after loss in wide spread
	t[11] = clamp01(0.25 + 0.20*news)   // lower theme concurrency after loss
	if s.Features.HoldMin > 0 && s.Features.HoldMin < 5 {
		t[1] = clamp01(t[1] + 0.18)
		t[3] = clamp01(t[3] - 0.08)
		t[2] = clamp01(t[2] + 0.10)
	}
	// Loss after seeing profit (MFE) → cut winners earlier next time.
	if mfe > 3 {
		t[4] = clamp01(t[4] - 0.12*clamp01(mfe/20))
		t[5] = clamp01(t[5] - 0.10*clamp01(mfe/25))
		t[7] = clamp01(t[7] - 0.16*clamp01(mfe/20))
		t[8] = clamp01(math.Max(0.18, t[8]-0.12*clamp01(mfe/20)))
	}
	// Deep MAE before loss → tighten SL / cut earlier.
	if mae > 5 {
		t[1] = clamp01(t[1] + 0.12*clamp01(mae/25))
		t[2] = clamp01(math.Min(t[2], clamp01((s.Features.TMaeMin+5)/90.0)+0.15))
	}
	// Human closed early with no auto reason — teach bank/cut behaviour from that hold.
	if s.Manual {
		t[1] = clamp01(t[1] + 0.12) // tighter SL after discretionary loss
		t[2] = clamp01(math.Min(t[2], holdNorm+0.05))
		t[3] = clamp01(t[3] - 0.10)
		t[7] = clamp01(t[7] - 0.08)
	}
	return t
}

func (m *MLP) forward(x []float64) (h1, h2, logits, rawParams []float64, pBuy, pSell float64) {
	h1 = make([]float64, mlpHidden)
	for i := 0; i < mlpHidden; i++ {
		s := m.B1[i]
		for j := 0; j < mlpInput; j++ {
			s += m.W1[i][j] * x[j]
		}
		h1[i] = relu(s)
	}
	h2 = make([]float64, mlpHidden2)
	for i := 0; i < mlpHidden2; i++ {
		s := m.B2[i]
		for j := 0; j < mlpHidden; j++ {
			s += m.W2[i][j] * h1[j]
		}
		h2[i] = relu(s)
	}
	logits = make([]float64, mlpOut)
	for i := 0; i < mlpOut; i++ {
		s := m.B3[i]
		for j := 0; j < mlpHidden2; j++ {
			s += m.W3[i][j] * h2[j]
		}
		logits[i] = s
	}
	pBuy, pSell = softmax2(logits[0], logits[1])
	rawParams = make([]float64, mlpParams)
	if len(m.W4) == mlpParams && len(m.B4) == mlpParams {
		for i := 0; i < mlpParams; i++ {
			s := m.B4[i]
			for j := 0; j < mlpHidden2; j++ {
				s += m.W4[i][j] * h2[j]
			}
			rawParams[i] = sigmoid(s)
		}
	} else {
		for i := range rawParams {
			rawParams[i] = 0.5
		}
	}
	return
}

func (m *MLP) PredictSide(f Features) (side string, conf, pBuy, pSell float64) {
	side, conf, pBuy, pSell, _ = m.Predict(f)
	return
}

func (m *MLP) Predict(f Features) (side string, conf, pBuy, pSell float64, params TradeParams) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, _, _, raw, pBuy, pSell := m.forward(FeatureVector(f))
	params = rawToParams(raw)
	if pBuy >= pSell {
		return "buy", pBuy, pBuy, pSell, params
	}
	return "sell", pSell, pBuy, pSell, params
}

// AdjustParamsForPath adapts manage thresholds from floating MFE/MAE of an open trade.
// Entry FeatureVector stays leak-free; this is manage-time context only.
func AdjustParamsForPath(p TradeParams, mfe, mae, floatBps, holdMin, tMfe, tMae float64) (TradeParams, string) {
	mfe = math.Max(0, mfe)
	mae = math.Max(0, mae)
	giveback := 0.0
	if mfe > 1 {
		giveback = clamp01((mfe - math.Max(0, floatBps)) / mfe)
	}
	note := ""
	if giveback >= 0.25 && mfe >= 4 {
		// Peak then fade → bank / trail / partial earlier (mirrors ParamTargets giveback).
		s := giveback
		p.BEBps = math.Max(3, p.BEBps*(1-0.35*s))
		p.TrailActivateBps = math.Max(4, p.TrailActivateBps*(1-0.30*s))
		p.PartialBps = math.Max(5, p.PartialBps*(1-0.40*s))
		p.PartialPct = math.Min(0.75, p.PartialPct+0.08*s)
		p.TrailDistMul = math.Max(0.25, p.TrailDistMul*(1-0.15*s))
		note = fmt.Sprintf("exc_giveback=%.0f%% mfe=%.1f", s*100, mfe)
	} else if mfe >= 8 && floatBps >= mfe*0.7 {
		p.BEBps = math.Max(3, p.BEBps*0.92)
		p.TrailActivateBps = math.Max(4, p.TrailActivateBps*0.94)
		note = fmt.Sprintf("exc_near_peak mfe=%.1f", mfe)
	}
	if mae >= 8 && floatBps < 0 {
		// Still underwater after deep MAE → don't rush BE/trail.
		p.BEBps = math.Min(22, p.BEBps*1.12)
		p.TrailActivateBps = math.Min(32, p.TrailActivateBps*1.08)
		if note == "" {
			note = fmt.Sprintf("exc_deep_mae=%.1f", mae)
		} else {
			note += fmt.Sprintf(" mae=%.1f", mae)
		}
	} else if mae >= 10 && floatBps > 0 {
		// Survived drawdown then recovered → lock sooner.
		p.BEBps = math.Max(3, p.BEBps*0.88)
		p.PartialBps = math.Max(5, p.PartialBps*0.90)
		if note == "" {
			note = fmt.Sprintf("exc_mae_recover=%.1f", mae)
		}
	}
	if tMfe > 0 && holdMin > tMfe+8 && giveback > 0.2 {
		p.PartialBps = math.Max(5, p.PartialBps*0.85)
		p.TrailActivateBps = math.Max(4, p.TrailActivateBps*0.88)
		if note == "" {
			note = fmt.Sprintf("exc_past_peak t_mfe=%.1f", tMfe)
		}
	}
	_ = tMae
	return p, note
}

func (m *MLP) Ready(minSamples int) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if minSamples <= 0 {
		minSamples = 10
	}
	return m.Samples >= minSamples && m.Epochs > 0
}

func (m *MLP) archString() string {
	return fmt.Sprintf("%d-%d-%d-%d+%d", mlpInput, mlpHidden, mlpHidden2, mlpOut, mlpParams)
}

func (m *MLP) Info() MLPInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return MLPInfo{
		Ready: m.Samples >= 10 && m.Epochs > 0, Samples: m.Samples, Epochs: m.Epochs,
		LastLoss: m.LastLoss, LastAcc: m.LastAcc, TrainedAt: m.TrainedAt, Version: m.Version,
		Arch: m.archString(),
	}
}

func (m *MLP) ensureParamHeadLocked(r *rand.Rand) {
	ok := len(m.W4) == mlpParams && len(m.B4) == mlpParams
	if ok && len(m.W4[0]) == mlpHidden2 {
		return
	}
	if r == nil {
		r = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	m.W4 = randMat(r, mlpParams, mlpHidden2, 1/math.Sqrt(mlpHidden2))
	m.B4 = make([]float64, mlpParams)
	m.Version = 4
}

func (m *MLP) Train(samples []EpisodeSample, epochs int, lr float64, seed int64) MLPInfo {
	if len(samples) == 0 || epochs <= 0 {
		return m.Info()
	}
	if lr <= 0 {
		lr = 0.02
	}
	r := rand.New(rand.NewSource(seed))
	idx := make([]int, len(samples))
	for i := range idx {
		idx[i] = i
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureParamHeadLocked(r)
	paramLR := lr * 0.7
	var lastLoss, lastAcc float64
	for ep := 0; ep < epochs; ep++ {
		r.Shuffle(len(idx), func(i, j int) { idx[i], idx[j] = idx[j], idx[i] })
		var lossSum float64
		correct := 0
		for _, ii := range idx {
			s := samples[ii]
			x := FeatureVector(s.Features)
			target := 0
			if s.Side == "sell" {
				target = 1
			}
			w := s.Weight
			if w <= 0 {
				w = 1
			}
			h1, h2, _, rawParams, pBuy, pSell := m.forward(x)
			probs := []float64{pBuy, pSell}
			p := probs[target]
			if p < 1e-8 {
				p = 1e-8
			}
			ce := -math.Log(p) * w
			pt := ParamTargets(s)
			var mse float64
			for k := 0; k < mlpParams; k++ {
				d := rawParams[k] - pt[k]
				mse += d * d
			}
			mse *= 0.35 * w
			lossSum += ce + mse
			pred := 0
			if pSell > pBuy {
				pred = 1
			}
			if pred == target {
				correct++
			}
			dLogit := make([]float64, 2)
			for k := 0; k < 2; k++ {
				t := 0.0
				if k == target {
					t = 1
				}
				dLogit[k] = (probs[k] - t) * w
			}
			dParam := make([]float64, mlpParams)
			for k := 0; k < mlpParams; k++ {
				dParam[k] = 0.35 * w * 2 * (rawParams[k] - pt[k]) * rawParams[k] * (1 - rawParams[k])
			}
			dH2 := make([]float64, mlpHidden2)
			for i := 0; i < mlpOut; i++ {
				m.B3[i] -= lr * dLogit[i]
				for j := 0; j < mlpHidden2; j++ {
					dH2[j] += m.W3[i][j] * dLogit[i]
					m.W3[i][j] -= lr * dLogit[i] * h2[j]
				}
			}
			for i := 0; i < mlpParams; i++ {
				m.B4[i] -= paramLR * dParam[i]
				for j := 0; j < mlpHidden2; j++ {
					dH2[j] += m.W4[i][j] * dParam[i]
					m.W4[i][j] -= paramLR * dParam[i] * h2[j]
				}
			}
			for j := 0; j < mlpHidden2; j++ {
				if h2[j] <= 0 {
					dH2[j] = 0
				}
			}
			dH1 := make([]float64, mlpHidden)
			for i := 0; i < mlpHidden2; i++ {
				m.B2[i] -= lr * dH2[i]
				for j := 0; j < mlpHidden; j++ {
					dH1[j] += m.W2[i][j] * dH2[i]
					m.W2[i][j] -= lr * dH2[i] * h1[j]
				}
			}
			for j := 0; j < mlpHidden; j++ {
				if h1[j] <= 0 {
					dH1[j] = 0
				}
			}
			for i := 0; i < mlpHidden; i++ {
				m.B1[i] -= lr * dH1[i]
				for j := 0; j < mlpInput; j++ {
					m.W1[i][j] -= lr * dH1[i] * x[j]
				}
			}
		}
		lastLoss = lossSum / float64(len(samples))
		lastAcc = float64(correct) / float64(len(samples))
		m.Epochs++
	}
	m.Samples = len(samples)
	m.LastLoss, m.LastAcc = lastLoss, lastAcc
	m.TrainedAt = time.Now().Format(time.RFC3339)
	m.Version = 4
	// Build info without Info() — that takes RLock and would deadlock under m.mu.Lock.
	return MLPInfo{
		Ready: m.Samples >= 10 && m.Epochs > 0, Samples: m.Samples, Epochs: m.Epochs,
		LastLoss: m.LastLoss, LastAcc: m.LastAcc, TrainedAt: m.TrainedAt, Version: m.Version,
		Arch: m.archString(),
	}
}

type mlpSnap struct {
	W1, W2, W3, W4 [][]float64
	B1, B2, B3, B4 []float64
	Epochs         int
	Samples        int
	LastLoss       float64
	LastAcc        float64
	TrainedAt      string
	Version        int
}

func (m *MLP) Save(path string) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	snap := mlpSnap{
		W1: m.W1, B1: m.B1, W2: m.W2, B2: m.B2, W3: m.W3, B3: m.B3, W4: m.W4, B4: m.B4,
		Epochs: m.Epochs, Samples: m.Samples, LastLoss: m.LastLoss, LastAcc: m.LastAcc,
		TrainedAt: m.TrainedAt, Version: m.Version,
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (m *MLP) Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var snap mlpSnap
	if err := json.Unmarshal(b, &snap); err != nil {
		return err
	}
	inDim := 0
	if len(snap.W1) > 0 {
		inDim = len(snap.W1[0])
	}
	if len(snap.W1) != mlpHidden || inDim != mlpInput ||
		len(snap.W2) != mlpHidden2 || len(snap.W3) != mlpOut {
		return fmt.Errorf("mlp arch mismatch (got in=%d want=%d)", inDim, mlpInput)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.W1, m.B1, m.W2, m.B2, m.W3, m.B3 = snap.W1, snap.B1, snap.W2, snap.B2, snap.W3, snap.B3
	m.W4, m.B4 = snap.W4, snap.B4
	m.Epochs, m.Samples = snap.Epochs, snap.Samples
	m.LastLoss, m.LastAcc = snap.LastLoss, snap.LastAcc
	m.TrainedAt, m.Version = snap.TrainedAt, snap.Version
	m.ensureParamHeadLocked(rand.New(rand.NewSource(time.Now().UnixNano())))
	m.Version = 4
	return nil
}

// BlendEntry applies MLP multipliers onto symbol/settings baselines.
func BlendEntry(baseSL, baseTP int, baseHoldMin, baseRisk, conf, minConf float64, p TradeParams) (sl, tp int, holdMin, risk float64, applied bool) {
	sl, tp = baseSL, baseTP
	holdMin, risk = baseHoldMin, baseRisk
	if conf < minConf*0.9 {
		return
	}
	strength := clamp01((conf - 0.45) / 0.50)
	if strength <= 0.05 {
		return
	}
	mix := func(mul float64) float64 { return 1 + (mul-1)*strength }
	slF := float64(baseSL) * mix(p.SLMul)
	tpF := float64(baseTP) * mix(p.TPMul)
	holdMin = baseHoldMin * mix(p.HoldMul)
	risk = baseRisk * mix(p.RiskMul)
	if slF < 50 {
		slF = 50
	}
	if tpF < 50 {
		tpF = 50
	}
	if holdMin < 10 {
		holdMin = 10
	}
	if holdMin > 360 {
		holdMin = 360
	}
	if risk < 0.15 {
		risk = 0.15
	}
	if risk > 1.25 {
		risk = 1.25
	}
	sl = int(math.Round(slF))
	tp = int(math.Round(tpF))
	applied = true
	return
}

// Deprecated name kept for call sites.
func BlendParams(baseSL, baseTP int, baseHoldMin, baseRisk, conf, minConf float64, p TradeParams) (sl, tp int, holdMin, risk float64, applied bool) {
	return BlendEntry(baseSL, baseTP, baseHoldMin, baseRisk, conf, minConf, p)
}
