package bot

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"ruderspiel/internal/data"
	"ruderspiel/internal/engine"
)

// Suggest returns a filled-in decision for a human's open phase: the "auto" button of the
// training and lineup screens. It is a proposal the player can change before submitting; it is
// never submitted itself. Suggestions see only the player's view, carry no perception noise and
// draw no randomness, so the same view always gives the same proposal.
//
// Training spends the points like a Taktiker bot. A regatta gets the best trainer and a lineup
// that fills the biggest boats first (see autoLineup). Other phases return ErrUnknownPhase.
func Suggest(g *engine.Game, playerID string) (engine.Decision, error) {
	if g.Over() {
		return engine.Decision{}, ErrGameOver
	}

	if !slices.Contains(g.Pending(), playerID) {
		return engine.Decision{}, fmt.Errorf("%w: %s", ErrNotPending, playerID)
	}

	d, err := data.Load()
	if err != nil {
		return engine.Decision{}, fmt.Errorf("bot: %w", err)
	}

	// The rng only feeds perception noise, which is reset to zero right away.
	b := newBrain(g, playerID, Taktiker, rand.New(rand.NewPCG(0, 0)), d)
	if b.me == nil {
		return engine.Decision{}, fmt.Errorf("%w: %s", ErrUnknownPlayer, playerID)
	}

	for id := range b.noise {
		b.noise[id] = 0
	}

	pv := b.view.Phase

	dec := engine.Decision{PhaseID: pv.ID, Kind: pv.Kind}
	switch pv.Kind {
	case engine.PhaseTraining:
		dec.Training = b.training(pv.Points, pv.MinRowers, pv.MaxRowers)
	case engine.PhaseRegatta:
		c := b.currentComp()
		dec.TrainerID = b.bestTrainer(teamOf(b.me), c, 0)
		dec.Entries = b.autoLineup(c)
	default:
		return engine.Decision{}, fmt.Errorf("%w %q", ErrUnknownPhase, pv.Kind)
	}

	return dec, nil
}

// autoLineup fills the races of c by boat size: eights first, then fours, pairs and singles. Each
// race takes the strongest eligible rowers (by the competition's stat weights) that are still
// free and the most valuable free own boat of its class. Among races with the same number of
// seats the one with fewer eligible rowers goes first, so a narrow race (say juniors only) is not
// left empty because an open race took its rowers. A race that cannot be manned is left out.
func (b *brain) autoLineup(c *compModel) []engine.Entry {
	tm := c.at(teamOf(b.me))
	pr := newProblem(c.races, tm, c.weights, b.noise)

	eligible := make([]int, len(c.races))
	for r := range c.races {
		for x := range tm.rowers {
			if pr.elig[r][x] {
				eligible[r]++
			}
		}
	}

	order := make([]int, len(c.races))
	for r := range order {
		order[r] = r
	}

	slices.SortStableFunc(order, func(a, b int) int {
		if d := c.races[b].Seats - c.races[a].Seats; d != 0 {
			return d
		}

		return eligible[a] - eligible[b]
	})

	pl := pr.newPlan()
	usedR := make([]bool, len(tm.rowers))
	usedB := make([]bool, len(tm.boats))

	for _, r := range order {
		crew := pr.buildCrew(r, usedR)
		if crew == nil {
			continue
		}

		boat, ok := pr.bestBoat(r, usedB)
		if !ok {
			continue
		}

		pl.crew[r], pl.boat[r] = crew, boat
		for _, x := range crew {
			usedR[x] = true
		}

		if boat >= 0 {
			usedB[boat] = true
		}
	}

	return pr.entries(pl)
}
