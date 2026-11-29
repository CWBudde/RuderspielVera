package engine

import (
	"slices"

	"ruderspiel/internal/data"
)

// validateThrows checks the reported tries of a selection: only at a mini game selection, at most
// one entry per picked rower and never more tries than a rower has. Missing tries are fine; the
// engine simulates them.
func validateThrows(mg *data.MiniGame, picked []string, throws []HoopThrows) error {
	if len(throws) == 0 {
		return nil
	}

	if mg == nil {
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

		if t.Hits < 0 || t.Hits > t.Thrown || t.Thrown > mg.Tries() {
			return invalid("err.throwsCount", "max", mg.Tries())
		}
	}

	return nil
}

// applyMiniGame simulates the tries a player did not make (game RNG, in the order of the picked
// rowers), grants the Motivation for the successes and returns the player's result prompt. kind
// (data.MiniGameHoops, data.MiniGameErgo) selects the message keys.
func (g *Game) applyMiniGame(pl *player, mg *data.MiniGame, kind string, d Decision) Msg {
	played := map[string]HoopThrows{}
	for _, t := range d.Throws {
		played[t.RowerID] = t
	}

	results := make([]Msg, 0, len(d.RowerIDs))

	for _, id := range d.RowerIDs {
		r := pl.rower(id)
		chance := mg.SuccessChance(r.stats[Stat(mg.Chance.Stat)])

		hits := played[id].Hits
		for range mg.Tries() - played[id].Thrown {
			if g.rng.IntN(100) < chance {
				hits++
			}
		}

		reward := mg.Motivation[hits]
		r.addStat(StatMotivation, reward)

		results = append(results, miniGameMsg(kind, "hoops.result", "ergo.result", "rower", rowerName(r), "hits", hits,
			"throws", mg.Tries(), "value", signed(reward)))
	}

	g.addLog("info", pl.id, miniGameMsg(kind, "log.hoops", "log.ergo", "player", pl.name, "results", list(results)))

	return miniGameMsg(kind, "prompt.hoopsResult", "prompt.ergoResult", "results", list(results))
}

// openMiniGameResult shows every player the results of their rowers, including simulated tries.
func (g *Game) openMiniGameResult(p *phase, kind string) {
	done := miniGameMsg(kind, "prompt.hoopsDone", "prompt.ergoDone")
	ack := g.newPhase(PhaseAck, stageMiniGame, g.allPlayerIDs(), p.title, done)
	ack.prompts = p.miniGameResults
}

// miniGameMsg is msg with the key of the mini game kind: hoopsKey for Korbwurf, ergoKey for ergo.
// Both keys are literals so the message catalog test sees them.
func miniGameMsg(kind, hoopsKey, ergoKey string, args ...any) Msg {
	if kind == data.MiniGameErgo {
		return msg(ergoKey, args...)
	}

	return msg(hoopsKey, args...)
}
