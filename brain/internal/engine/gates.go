package engine

import (
	"math"
	"strings"
	"unicode"

	"smile/brain/internal/ml"
	"smile/brain/internal/store"
)

// pairCurrencies returns base/quote (e.g. EURUSDm → EUR, USD).
func pairCurrencies(symbol string) (string, string) {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	s = b.String()
	if len(s) < 6 {
		return s, ""
	}
	return s[:3], s[3:6]
}

func themeKeys(symbol string) []string {
	a, b := pairCurrencies(symbol)
	out := []string{}
	if a != "" {
		out = append(out, a)
	}
	if b != "" {
		out = append(out, b)
	}
	return out
}

// themeHeat counts how many open positions share a currency with symbol.
func themeHeat(market store.MarketSnapshot, symbol string) int {
	keys := map[string]struct{}{}
	for _, k := range themeKeys(symbol) {
		keys[k] = struct{}{}
	}
	if len(keys) == 0 {
		return 0
	}
	n := 0
	for _, p := range market.Positions {
		if p.Symbol == symbol {
			continue
		}
		for _, k := range themeKeys(p.Symbol) {
			if _, ok := keys[k]; ok {
				n++
				break
			}
		}
	}
	return n
}

// entryVeto applies hard news/spread/theme gates (thresholds trainable via MLP).
func (e *Engine) entryVeto(sym store.SymbolTick, feat ml.Features, st Settings, conf float64, p ml.TradeParams) (ok bool, reason string) {
	if !st.SmileHardVeto {
		return true, ""
	}
	newsThresh := st.SmileNewsVeto
	spreadMul := st.SmileSpreadVetoMul
	themeMax := float64(st.SmileThemeMax)
	if st.SmileMLPAdaptParams && e.mlp != nil && e.mlp.Ready(10) && conf >= st.SmileMLPMinConf*0.85 {
		// Blend settings with MLP-learned veto/theme policy.
		strength := clamp01((conf - 0.45) / 0.5)
		newsThresh = newsThresh*(1-strength) + p.NewsVeto*strength
		spreadMul = spreadMul*(1-strength) + p.SpreadVetoMul*strength
		themeMax = themeMax*(1-strength) + p.ThemeMax*strength
	}
	if feat.NewsNear >= newsThresh && newsThresh > 0 {
		return false, "news_veto"
	}
	maxSpread := st.EAMaxSpreadPoints * spreadMul
	if maxSpread > 0 && sym.Spread > maxSpread {
		return false, "spread_veto"
	}
	return true, ""
}

func (e *Engine) themeAllows(market store.MarketSnapshot, symbol string, st Settings, conf float64, p ml.TradeParams) (ok bool, reason string) {
	themeMax := float64(st.SmileThemeMax)
	if themeMax <= 0 {
		themeMax = 2
	}
	if st.SmileMLPAdaptParams && e.mlp != nil && e.mlp.Ready(10) && conf >= st.SmileMLPMinConf*0.85 {
		strength := clamp01((conf - 0.45) / 0.5)
		themeMax = themeMax*(1-strength) + p.ThemeMax*strength
	}
	limit := int(math.Round(themeMax))
	if limit < 1 {
		limit = 1
	}
	if heat := themeHeat(market, symbol); heat >= limit {
		return false, "theme_heat"
	}
	return true, ""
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
