package gameservice

import (
	mrand "math/rand/v2"

	"ruderspiel/internal/engine"
)

// SimpleDecider is a minimal, always-legal decider that only uses the public view: it trains one
// random rower (a camp team: one point each for the next rowers, the rest on the first), picks the
// first rowers (the camp team for volleyball), never swaps, never enters races and drafts the
// first card.
// It is a fallback for tests and for running the server without internal/bot.
func SimpleDecider(g *engine.Game, playerID string, _ int, rng *mrand.Rand) (engine.Decision, error) {
	v := g.View(playerID)
	pv := v.Phase
	dec := engine.Decision{PhaseID: pv.ID, Kind: pv.Kind}
	var rowers []engine.RowerView

	for _, p := range v.Players {
		if p.ID == playerID {
			rowers = p.Rowers
		}
	}

	switch pv.Kind {
	case engine.PhaseTraining:
		if len(rowers) > 0 && pv.Points > 0 {
			first := rng.IntN(len(rowers))
			stat := engine.TrainableStats[rng.IntN(len(engine.TrainableStats))]
			n := max(1, min(pv.MinRowers, len(rowers), pv.Points))

			for i := range n {
				pts := 1
				if i == 0 {
					pts = pv.Points - n + 1
				}

				id := rowers[(first+i)%len(rowers)].ID
				dec.Training = append(dec.Training, engine.TrainingAlloc{RowerID: id, Stat: stat, Points: pts})
			}
		}
	case engine.PhaseSelection:
		if pv.Team != nil {
			dec.RowerIDs = pv.Team

			break
		}

		for _, r := range rowers {
			if len(dec.RowerIDs) < pv.Count && pv.SelectionAllows(r.Age) {
				dec.RowerIDs = append(dec.RowerIDs, r.ID)
			}
		}
	case engine.PhaseDraft:
		if len(pv.DraftOffer) > 0 {
			dec.DraftCardID = pv.DraftOffer[0].ID
		}
	}

	return dec, nil
}
