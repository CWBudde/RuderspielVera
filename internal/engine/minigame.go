package engine

import (
	"math"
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
	if kind == data.MiniGameVolleyball {
		done = msg("prompt.volleyballDone")
	}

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

// openVolleyball follows a camp with a volleyball game: every player's team is the rowers that
// got camp points (Seelenzwilling mirrors do not count), in the order of the allocations.
func (g *Game) openVolleyball(camp *phase) {
	mg := camp.camp.Volleyball
	sel := &data.Selection{Count: camp.camp.MinRowers, Volleyball: mg}
	p := g.newPhase(PhaseSelection, stageNone, g.allPlayerIDs(), camp.title,
		msg("prompt.volleyball", "rallies", mg.Tries()))
	p.count, p.selection = sel.Count, sel
	p.miniGameResults = map[string]Msg{}
	p.team = map[string][]string{}

	for _, id := range camp.required {
		var team []string

		for _, a := range camp.decisions[id].Training {
			if !slices.Contains(team, a.RowerID) {
				team = append(team, a.RowerID)
			}
		}

		p.team[id] = team
	}
}

// validateVolleyball checks a volleyball decision: exactly the player's team and at most the
// game's rallies, never more won than played.
func validateVolleyball(mg *data.MiniGame, team []string, dec Decision) error {
	ids := slices.Compact(slices.Sorted(slices.Values(dec.RowerIDs)))
	if len(ids) != len(dec.RowerIDs) || len(ids) != len(team) {
		return invalid("err.volleyballTeam")
	}

	for _, id := range ids {
		if !slices.Contains(team, id) {
			return invalid("err.volleyballTeam")
		}
	}

	if len(dec.Throws) > 0 {
		return invalid("err.throwsNotAllowed")
	}

	if r := dec.Rallies; r != nil && (r.Won < 0 || r.Won > r.Played || r.Played > mg.Tries()) {
		return invalid("err.ralliesCount", "max", mg.Tries())
	}

	return nil
}

// applyVolleyball simulates the rallies the player did not play (game RNG) with the success
// chance of the team's mean stat and gives every team rower the Motivation for the rallies won.
func (g *Game) applyVolleyball(pl *player, mg *data.MiniGame, dec Decision) Msg {
	team := make([]*rower, 0, len(dec.RowerIDs))
	sum := 0

	for _, id := range dec.RowerIDs {
		r := pl.rower(id)
		team = append(team, r)
		sum += r.stats[Stat(mg.Chance.Stat)]
	}

	mean := 0
	if len(team) > 0 {
		mean = int(math.Round(float64(sum) / float64(len(team))))
	}

	chance := mg.SuccessChance(mean)

	played, won := 0, 0
	if dec.Rallies != nil {
		played, won = dec.Rallies.Played, dec.Rallies.Won
	}

	for range mg.Tries() - played {
		if g.rng.IntN(100) < chance {
			won++
		}
	}

	reward := mg.Motivation[won]
	names := make([]any, 0, len(team))

	for _, r := range team {
		r.addStat(StatMotivation, reward)
		names = append(names, rowerName(r))
	}

	result := msg("volleyball.result", "won", won, "rallies", mg.Tries(), "value", signed(reward),
		"rowers", names)
	g.addLog("info", pl.id, msg("log.volleyball", "player", pl.name, "result", result))

	return msg("prompt.volleyballResult", "result", result)
}
