package bot

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"ruderspiel/internal/engine"
)

// suggestDecider takes the suggestion where there is one and decides like a Taktiker elsewhere.
func suggestDecider(g *engine.Game, pid string, rng *rand.Rand) (engine.Decision, error) {
	switch g.CurrentPhase(pid).Kind {
	case engine.PhaseTraining, engine.PhaseRegatta:
		return Suggest(g, pid)
	default:
		return Decide(g, pid, Taktiker, rng)
	}
}

func TestSuggestionsNeverRejected(t *testing.T) {
	t.Parallel()

	seasons := 20
	if testing.Short() {
		seasons = 4
	}

	ds := []decider{suggestDecider, botDecider(Taktiker), botDecider(Bauchgefuehl)}
	for seed := uint64(1); seed <= uint64(seasons); seed++ {
		playSeason(t, seed, ds)
	}
}

func TestSuggestIsDeterministic(t *testing.T) {
	t.Parallel()

	for _, kind := range []engine.PhaseKind{engine.PhaseTraining, engine.PhaseRegatta} {
		g := playUntilKind(t, 3, kind, 2)

		a, err := Suggest(g, "p0")
		if err != nil {
			t.Fatal(err)
		}

		b, err := Suggest(g, "p0")
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(a, b) {
			t.Fatalf("%s: suggestions differ:\n%+v\n%+v", kind, a, b)
		}
	}
}

func TestSuggestRejectsOtherPhases(t *testing.T) {
	t.Parallel()

	g := playUntilKind(t, 1, engine.PhaseSelection, 1)

	_, err := Suggest(g, "p0")
	if !errors.Is(err, ErrUnknownPhase) {
		t.Fatalf("selection: got %v, want ErrUnknownPhase", err)
	}
}

// TestAutoLineupFillsBigBoatsFirst checks at every regatta of a season that the biggest race
// entered gets the team's strongest rower that may start in it.
func TestAutoLineupFillsBigBoatsFirst(t *testing.T) {
	t.Parallel()

	for n := 1; n <= 6; n++ {
		checkBigBoatsFirst(t, playUntilKind(t, 5, engine.PhaseRegatta, n), n)
	}
}

func checkBigBoatsFirst(t *testing.T, g *engine.Game, regatta int) {
	t.Helper()

	dec, err := Suggest(g, "p0")
	if err != nil {
		t.Fatal(err)
	}

	v := g.View("p0")
	comp := v.Phase.Competition
	me := v.Players[slices.IndexFunc(v.Players, func(p engine.PlayerSummary) bool { return p.ID == "p0" })]

	var big *engine.Entry
	var bigRace engine.RaceSpec

	for i, e := range dec.Entries {
		r := comp.Races[slices.IndexFunc(comp.Races, func(r engine.RaceSpec) bool { return r.ID == e.RaceID })]
		if big == nil || r.Seats > bigRace.Seats {
			big, bigRace = &dec.Entries[i], r
		}
	}

	if big == nil || bigRace.Mixed {
		return
	}

	best, bestV := "", -1.0

	for _, rw := range me.Rowers {
		if !slices.Contains(bigRace.Ages, rw.Age) || !slices.Contains(bigRace.Genders, rw.Gender) {
			continue
		}

		if w := weighted(rw.Stats, comp.Weights); w > bestV {
			best, bestV = rw.ID, w
		}
	}

	if !slices.Contains(big.RowerIDs, best) {
		t.Fatalf("regatta %d: race %s (%d seats) lacks the strongest eligible rower %s: %v",
			regatta, bigRace.ID, bigRace.Seats, best, big.RowerIDs)
	}
}
