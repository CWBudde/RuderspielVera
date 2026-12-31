package bot

import (
	"cmp"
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
// draft is what the player has set so far (its zero value means nothing); only the fields of the open
// phase are read. The proposal keeps it and fills in the rest; it changes only what the rules do not
// allow. Open seats of a draft entry are "" in RowerIDs.
//
// Training spends the points like a Taktiker bot. A regatta gets the best trainer and a lineup
// that fills the biggest boats first (see autoLineup). Other phases return ErrUnknownPhase.
func Suggest(g *engine.Game, playerID string, draft engine.Decision) (engine.Decision, error) {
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
		dec.Training = b.training(pv.Points, pv.MinRowers, pv.MaxRowers,
			b.keepTraining(draft.Training, pv.Points, pv.MinRowers, pv.MaxRowers))
	case engine.PhaseRegatta:
		c := b.currentComp()

		dec.TrainerID = draft.TrainerID
		if !slices.ContainsFunc(b.me.Trainers, func(t engine.TrainerView) bool { return t.ID == draft.TrainerID }) {
			dec.TrainerID = b.bestTrainer(teamOf(b.me), c, 0)
		}

		dec.Entries = b.autoLineup(c, draft.Entries)
	default:
		return engine.Decision{}, fmt.Errorf("%w %q", ErrUnknownPhase, pv.Kind)
	}

	return dec, nil
}

// keepTraining returns the part of a training draft that the rules allow: own rowers, trainable
// stats, at most points in total and at most maxRowers rowers. If the points left over cannot reach
// minRowers rowers, the largest allocations give some back.
func (b *brain) keepTraining(draft []engine.TrainingAlloc, points, minRowers, maxRowers int) []engine.TrainingAlloc {
	var kept []engine.TrainingAlloc

	perRower := map[string]int{}
	left := points

	for _, a := range draft {
		owned := slices.ContainsFunc(b.me.Rowers, func(r engine.RowerView) bool { return r.ID == a.RowerID })
		full := maxRowers > 0 && len(perRower) >= maxRowers && perRower[a.RowerID] == 0

		a.Points = min(a.Points, left)
		if !owned || full || a.Points <= 0 || !engine.Trainable(a.Stat) {
			continue
		}

		kept = append(kept, a)
		perRower[a.RowerID] += a.Points
		left -= a.Points
	}

	for missing := min(minRowers, len(b.me.Rowers)) - len(perRower); left < missing; left++ {
		most := -1

		for i, a := range kept {
			// The last point of a rower stays: taking it would only make another rower missing.
			if a.Points > 0 && perRower[a.RowerID] > 1 && (most < 0 || a.Points > kept[most].Points) {
				most = i
			}
		}

		if most < 0 {
			break
		}

		kept[most].Points--
		perRower[kept[most].RowerID]--
	}

	return kept
}

// keptEntry is the legal part of a draft entry, as indices into the problem's rowers and boats.
type keptEntry struct {
	seats []int // -1 = open seat
	boat  int   // -1 = none
	cox   int   // -1 = none
}

// started reports whether the player has seated somebody.
func (k *keptEntry) started() bool {
	return slices.ContainsFunc(k.seats, func(x int) bool { return x >= 0 })
}

// keep reads a draft lineup. It drops unknown races, rowers who are not owned, not eligible or
// seated before, and boats of another class or used before. The result has one entry per race.
func (pr *problem) keep(draft []engine.Entry) []keptEntry {
	kept := make([]keptEntry, len(pr.races))
	for r, race := range pr.races {
		kept[r] = keptEntry{seats: emptySeats(race.Seats), boat: -1, cox: -1}
	}

	usedR := make([]bool, len(pr.rowers))

	for _, en := range draft {
		ri := slices.IndexFunc(pr.races, func(r engine.RaceSpec) bool { return r.ID == en.RaceID })
		if ri < 0 || kept[ri].started() {
			continue
		}

		k := &kept[ri]

		for seat, id := range en.RowerIDs[:min(len(en.RowerIDs), len(k.seats))] {
			x := pr.rowerIndex(id)
			if x >= 0 && !usedR[x] && pr.elig[ri][x] {
				k.seats[seat], usedR[x] = x, true
			}
		}

		if pr.races[ri].Cox != "" {
			k.cox = pr.rowerIndex(en.CoxID)
		}

		if needsBoat(pr.races[ri]) {
			k.boat = slices.IndexFunc(pr.boats, func(b engine.BoatView) bool {
				return b.ID == en.BoatID && b.Class == pr.races[ri].Class
			})
		}
	}

	dropSharedBoats(kept, len(pr.boats))

	return kept
}

// dropSharedBoats leaves a boat picked for two races to the one with rowers in it, else the first.
func dropSharedBoats(kept []keptEntry, boats int) {
	used := make([]bool, boats)

	for _, started := range []bool{true, false} {
		for r := range kept {
			k := &kept[r]
			if k.boat < 0 || k.started() != started {
				continue
			}

			if used[k.boat] {
				k.boat = -1
				continue
			}

			used[k.boat] = true
		}
	}
}

func (pr *problem) rowerIndex(id string) int {
	return slices.IndexFunc(pr.rowers, func(r engine.RowerView) bool { return r.ID == id })
}

// mark sets whether the rowers and the boat of k are in use.
func (k *keptEntry) mark(usedR, usedB []bool, used bool) {
	for _, x := range k.seats {
		if x >= 0 {
			usedR[x] = used
		}
	}

	if k.boat >= 0 {
		usedB[k.boat] = used
	}
}

// complete mans the open seats of draft in race ri and picks a boat. ok is false when the race cannot
// be entered.
func (pr *problem) complete(ri int, draft *keptEntry, usedR, usedB []bool) (keptEntry, bool) {
	out := keptEntry{boat: draft.boat, cox: draft.cox}

	// The chosen cox rows in this boat only if there is nobody else.
	if draft.cox >= 0 && !usedR[draft.cox] {
		usedR[draft.cox] = true
		out.seats = pr.fillCrew(ri, draft.seats, usedR)
		usedR[draft.cox] = false
	}

	if out.seats == nil {
		out.seats = pr.fillCrew(ri, draft.seats, usedR)
	}

	if out.seats == nil {
		return out, false
	}

	// No boat in a started race with loan boats means the loan boat: the UI shows it as selected.
	if out.boat < 0 && (!draft.started() || !pr.races[ri].LoanBoat) {
		var ok bool

		out.boat, ok = pr.bestBoat(ri, usedB)
		if !ok {
			return out, false
		}
	}

	if slices.Contains(out.seats, out.cox) {
		out.cox = -1
	}

	return out, true
}

// autoLineup completes a draft lineup of c. The races the player has started come first, then the
// others; both by boat size: eights, then fours, pairs and singles. Seated rowers and chosen boats
// stay reserved for their race. Each race takes the strongest eligible rowers (by the competition's
// stat weights) that are still free and the most valuable free own boat of its class. Among races
// with the same number of seats the one with fewer eligible rowers goes first, so a narrow race (say
// juniors only) is not left empty because an open race took its rowers. A race that cannot be manned
// is left out and frees its rowers and boat.
func (b *brain) autoLineup(c *compModel, draft []engine.Entry) []engine.Entry {
	tm := c.at(teamOf(b.me))
	pr := newProblem(c.races, tm, c.weights, b.noise)
	kept := pr.keep(draft)

	pl := pr.newPlan()
	usedR := make([]bool, len(tm.rowers))
	usedB := make([]bool, len(tm.boats))

	for r := range kept {
		kept[r].mark(usedR, usedB, true)
	}

	coxes := map[string]int{} // race ID -> the player's cox

	for _, r := range pr.autoOrder(kept) {
		kept[r].mark(usedR, usedB, false)

		en, ok := pr.complete(r, &kept[r], usedR, usedB)
		if !ok {
			continue
		}

		en.mark(usedR, usedB, true)
		pl.crew[r], pl.boat[r] = en.seats, en.boat

		if en.cox >= 0 {
			coxes[c.races[r].ID] = en.cox
		}
	}

	entries := pr.entries(pl)
	for i := range entries {
		if x, ok := coxes[entries[i].RaceID]; ok {
			entries[i].CoxID = tm.rowers[x].ID
		}
	}

	return entries
}

// autoOrder is the order in which autoLineup fills the races.
func (pr *problem) autoOrder(kept []keptEntry) []int {
	eligible := make([]int, len(pr.races))
	order := make([]int, len(pr.races))

	for r := range pr.races {
		order[r] = r

		for x := range pr.rowers {
			if pr.elig[r][x] {
				eligible[r]++
			}
		}
	}

	slices.SortStableFunc(order, func(a, b int) int {
		if sa, sb := kept[a].started(), kept[b].started(); sa != sb {
			if sa {
				return -1
			}

			return 1
		}

		return cmp.Or(pr.races[b].Seats-pr.races[a].Seats, eligible[a]-eligible[b])
	})

	return order
}
