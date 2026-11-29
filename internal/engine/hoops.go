package engine

import (
	"slices"

	"ruderspiel/internal/data"
)

// validateThrows checks the reported throws of a selection: only at a hoops selection, at most one
// entry per picked rower and never more throws than a rower has. Missing throws are fine; the
// engine simulates them.
func validateThrows(hoops *data.Hoops, picked []string, throws []HoopThrows) error {
	if len(throws) == 0 {
		return nil
	}

	if hoops == nil {
		return invalid("err.throwsNotAllowed")
	}

	seen := map[string]bool{}

	for _, t := range throws {
		if !slices.Contains(picked, t.RowerID) {
			return invalid("err.throwsRower")
		}

		if seen[t.RowerID] {
			return invalid("err.throwsTwice")
		}

		seen[t.RowerID] = true

		if t.Hits < 0 || t.Hits > t.Thrown || t.Thrown > hoops.Throws() {
			return invalid("err.throwsCount", "max", hoops.Throws())
		}
	}

	return nil
}

// applyHoops simulates the throws a player did not make (game RNG, in the order of the picked
// rowers), grants the Motivation for the hits and returns the player's result prompt.
func (g *Game) applyHoops(pl *player, hoops *data.Hoops, d Decision) Msg {
	played := map[string]HoopThrows{}
	for _, t := range d.Throws {
		played[t.RowerID] = t
	}

	results := make([]Msg, 0, len(d.RowerIDs))

	for _, id := range d.RowerIDs {
		r := pl.rower(id)
		chance := hoops.HitChance(r.stats[StatTechnik])

		hits := played[id].Hits
		for range hoops.Throws() - played[id].Thrown {
			if g.rng.IntN(100) < chance {
				hits++
			}
		}

		reward := hoops.Motivation[hits]
		r.addStat(StatMotivation, reward)

		results = append(results, msg("hoops.result", "rower", rowerName(r), "hits", hits,
			"throws", hoops.Throws(), "value", signed(reward)))
	}

	g.addLog("info", pl.id, msg("log.hoops", "player", pl.name, "results", list(results)))

	return msg("prompt.hoopsResult", "results", list(results))
}

// openHoopsResult shows every player the results of their rowers, including simulated throws.
func (g *Game) openHoopsResult(p *phase) {
	ack := g.newPhase(PhaseAck, stageHoops, g.allPlayerIDs(), p.title, msg("prompt.hoopsDone"))
	ack.prompts = p.hoopsResults
}
