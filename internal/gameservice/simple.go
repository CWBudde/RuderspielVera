package gameservice

import (
	mrand "math/rand/v2"

	"ruderspiel/internal/engine"
)

// SimpleDecider is a minimal, always-legal decider that only uses the public view: it trains one
// random rower (a camp team: one point each for the next rowers, the rest on the first), picks the
// first rowers (the camp team for volleyball), never swaps, never enters races and drafts the
// first card. In the Mörderspiel everybody stays at the first place and the last rival is accused.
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
		dec.Training = simpleTraining(pv, rowers, rng)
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
	case engine.PhaseMurderDay:
		dec.Places = simplePlaces(pv.Murder, playerID)
	case engine.PhaseMurderVote:
		dec.AccusedID = simpleAccused(pv.Murder, playerID)
	case engine.PhaseDraft:
		if len(pv.DraftOffer) > 0 {
			dec.DraftCardID = pv.DraftOffer[0].ID
		}
	}

	return dec, nil
}

// simplePlaces sends every living rower of the player to the first place.
func simplePlaces(murder *engine.MurderView, playerID string) []engine.MurderPlace {
	var out []engine.MurderPlace

	for _, p := range murder.People {
		if p.PlayerID == playerID && p.Out == "" {
			out = append(out, engine.MurderPlace{RowerID: p.RowerID, Place: murder.Places[0]})
		}
	}

	return out
}

// simpleAccused is the last living rival, or any living rower if no rival is left.
func simpleAccused(murder *engine.MurderView, playerID string) string {
	accused := ""

	for _, p := range murder.People {
		if p.Out == "" && (accused == "" || p.PlayerID != playerID) {
			accused = p.RowerID
		}
	}

	return accused
}

// simpleTraining puts all points on one random rower and stat; a camp team gets one point each
// for the next rowers.
func simpleTraining(pv engine.PhaseView, rowers []engine.RowerView, rng *mrand.Rand) []engine.TrainingAlloc {
	if len(rowers) == 0 || pv.Points <= 0 {
		return nil
	}

	first := rng.IntN(len(rowers))
	stat := engine.TrainableStats[rng.IntN(len(engine.TrainableStats))]
	count := max(1, min(pv.MinRowers, len(rowers), pv.Points))
	out := make([]engine.TrainingAlloc, 0, count)

	for i := range count {
		pts := 1
		if i == 0 {
			pts = pv.Points - count + 1
		}

		out = append(out, engine.TrainingAlloc{RowerID: rowers[(first+i)%len(rowers)].ID, Stat: stat, Points: pts})
	}

	return out
}
