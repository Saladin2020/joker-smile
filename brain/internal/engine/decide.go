package engine

import (
	"smile/brain/internal/store"
)

func (e *Engine) decide(st Settings, market store.MarketSnapshot) (*store.Signal, string) {
	if len(market.Symbols) == 0 {
		e.emitSkip("no_market", "waiting EA market.json", []string{"attach JokerSmileBrain.mq4"})
		return nil, "no market snapshot"
	}

	e.pruneManaged(market)

	// 0) Manage open smile trades first (BE / trail / partial) — MLP policy
	if sig := e.manageOpenPositions(st, market); sig != nil {
		return sig, "manage " + sig.Action
	}

	// 1) Live: match promoted patterns only (paper_mode → emit as paper)
	if !st.SmileExploreOnly {
		if sig := e.matchLivePattern(st, market); sig != nil {
			return sig, "live pattern"
		}
	}

	// 2) Explore lab (random) — เรียนรู้หลังบ้านเสมอ
	if st.SmileExploreRate > 0 && e.rng.Float64() < st.SmileExploreRate {
		if sig := e.openLabExplore(st, market); sig != nil {
			return sig, "explore"
		}
	}

	e.emitSkip("wait", "no live match; explore cooldown", []string{"training patterns in lab"})
	return nil, "waiting pattern / explore cooldown"
}
