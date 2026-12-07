package engine

import (
	"math"

	"smile/brain/internal/db"
)

func ema(prev, x, alpha float64) float64 {
	if prev <= 0 {
		return x
	}
	return prev*(1-alpha) + x*alpha
}

// observeSymbolOutcome trains per-pair TP/SL/hold baselines from closed episodes.
func (e *Engine) observeSymbolOutcome(symbol string, win bool, profitBps, holdMin float64, st Settings) {
	if e.database == nil || symbol == "" {
		return
	}
	b, _ := e.database.GetSymbolBase(symbol)
	if b == nil {
		b = &db.SymbolBase{
			Symbol:      symbol,
			EmaTPPoints: float64(st.SmileTPPoints),
			EmaSLPoints: float64(st.SmileSLPoints),
			EmaHoldMin:  st.SmileMaxHoldMin,
		}
	}
	alpha := 0.12
	b.N++
	if holdMin > 0 {
		b.EmaHoldMin = ema(b.EmaHoldMin, holdMin, alpha)
	}
	if win {
		b.Wins++
		b.EmaWinBps = ema(b.EmaWinBps, math.Abs(profitBps), alpha)
		// Map realized win bps → TP points scale vs settings bps baseline.
		if st.SmileTPBps > 0 {
			obsTP := float64(st.SmileTPPoints) * (math.Abs(profitBps) / st.SmileTPBps)
			if obsTP < 80 {
				obsTP = 80
			}
			if obsTP > float64(st.SmileTPPoints)*2.2 {
				obsTP = float64(st.SmileTPPoints) * 2.2
			}
			b.EmaTPPoints = ema(b.EmaTPPoints, obsTP, alpha)
		}
		if holdMin > 0 {
			b.EmaHoldMin = ema(b.EmaHoldMin, holdMin, alpha*0.8)
		}
	} else {
		b.EmaLossBps = ema(b.EmaLossBps, math.Abs(profitBps), alpha)
		if st.SmileSLBps > 0 {
			obsSL := float64(st.SmileSLPoints) * (math.Abs(profitBps) / st.SmileSLBps)
			if obsSL < 60 {
				obsSL = 60
			}
			if obsSL > float64(st.SmileSLPoints)*2.0 {
				obsSL = float64(st.SmileSLPoints) * 2.0
			}
			// Losses → gently widen SL baseline for this pair.
			b.EmaSLPoints = ema(b.EmaSLPoints, obsSL, alpha)
		}
	}
	_ = e.database.UpsertSymbolBase(*b)
}

// symbolBaselines returns learned TP/SL/hold for a pair (falls back to settings).
func (e *Engine) symbolBaselines(symbol string, st Settings) (sl, tp int, hold float64) {
	sl, tp = st.SmileSLPoints, st.SmileTPPoints
	hold = st.SmileMaxHoldMin
	if e.database == nil || symbol == "" {
		return
	}
	b, err := e.database.GetSymbolBase(symbol)
	if err != nil || b == nil || b.N < 5 {
		return
	}
	if b.EmaSLPoints >= 60 {
		sl = int(math.Round(b.EmaSLPoints))
	}
	if b.EmaTPPoints >= 80 {
		tp = int(math.Round(b.EmaTPPoints))
	}
	if b.EmaHoldMin >= 10 {
		hold = b.EmaHoldMin
	}
	return
}
