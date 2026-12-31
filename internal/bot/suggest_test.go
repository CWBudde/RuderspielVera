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
		return Suggest(g, pid, engine.Decision{})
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

// randomDraft returns a partial decision: a random legal one with holes, partly spoilt by illegal input.
func randomDraft(t *testing.T, g *engine.Game, pid string, rng *rand.Rand) engine.Decision {
	t.Helper()

	dec, err := randomDecider(g, pid, rng)
	if err != nil {
		t.Fatal(err)
	}

	dec.Training = slices.Clone(dec.Training)
	for i := range dec.Training {
		dec.Training[i].Points = rng.IntN(dec.Training[i].Points + 1)
	}

	entries := make([]engine.Entry, 0, len(dec.Entries))

	for _, e := range dec.Entries {
		e.RowerIDs = slices.Clone(e.RowerIDs)
		for i := range e.RowerIDs {
			if rng.IntN(3) == 0 {
				e.RowerIDs[i] = ""
			}
		}

		entries = append(entries, e)
	}

	dec.Entries = entries

	if rng.IntN(2) == 0 { // legal draft
		return dec
	}

	rowers := g.View(pid).Players[slices.IndexFunc(g.View(pid).Players, func(p engine.PlayerSummary) bool {
		return p.ID == pid
	})].Rowers

	for range 4 {
		dec.Training = append(dec.Training, engine.TrainingAlloc{
			RowerID: rowers[rng.IntN(len(rowers))].ID, Stat: engine.StatTechnik, Points: rng.IntN(12) - 1,
		})
	}

	dec.Training = append(dec.Training,
		engine.TrainingAlloc{RowerID: "nobody", Stat: engine.StatTechnik, Points: 1},
		engine.TrainingAlloc{RowerID: rowers[0].ID, Stat: engine.StatMotivation, Points: 1})

	for i := range dec.Entries {
		for seat := range dec.Entries[i].RowerIDs {
			if rng.IntN(3) == 0 {
				dec.Entries[i].RowerIDs[seat] = rowers[rng.IntN(len(rowers))].ID
			}
		}

		dec.Entries[i].BoatID = dec.Entries[0].BoatID
		dec.Entries[i].CoxID = rowers[rng.IntN(len(rowers))].ID
	}

	dec.Entries = append(dec.Entries, engine.Entry{RaceID: "nowhere", RowerIDs: []string{rowers[0].ID}})
	dec.TrainerID = "nobody"

	return dec
}

// TestSuggestCompletesAnyDraft: whatever the player has set, the engine accepts the proposal.
func TestSuggestCompletesAnyDraft(t *testing.T) {
	t.Parallel()

	seasons := 20
	if testing.Short() {
		seasons = 4
	}

	drafting := func(g *engine.Game, pid string, rng *rand.Rand) (engine.Decision, error) {
		switch g.CurrentPhase(pid).Kind {
		case engine.PhaseTraining, engine.PhaseRegatta:
			return Suggest(g, pid, randomDraft(t, g, pid, rng))
		default:
			return Decide(g, pid, Taktiker, rng)
		}
	}

	for seed := uint64(1); seed <= uint64(seasons); seed++ {
		playSeason(t, seed, []decider{drafting, drafting, botDecider(Bauchgefuehl)})
	}
}

// TestSuggestKeepsCompleteDecision: a complete legal decision comes back as it is.
func TestSuggestKeepsCompleteDecision(t *testing.T) {
	t.Parallel()

	for count := 1; count <= 6; count++ {
		g := playUntilKind(t, 7, engine.PhaseRegatta, count)

		want, err := Decide(g, "p0", Bauchgefuehl, rand.New(rand.NewPCG(1, 1)))
		if err != nil {
			t.Fatal(err)
		}

		got, err := Suggest(g, "p0", want)
		if err != nil {
			t.Fatal(err)
		}

		if got.TrainerID != want.TrainerID {
			t.Fatalf("trainer %s, want %s", got.TrainerID, want.TrainerID)
		}

		for _, e := range want.Entries {
			if !slices.ContainsFunc(got.Entries, func(x engine.Entry) bool { return reflect.DeepEqual(x, e) }) {
				t.Fatalf("regatta %d: entry %+v changed: %+v", count, e, got.Entries)
			}
		}
	}

	g := playUntilKind(t, 7, engine.PhaseTraining, 1)
	pv := g.CurrentPhase("p0")
	want := engine.Decision{Training: []engine.TrainingAlloc{
		{RowerID: g.View("p0").Players[0].Rowers[0].ID, Stat: engine.StatTechnik, Points: pv.Points},
	}}

	if pv.MinRowers > 1 {
		t.Fatal("test needs a training without a minimum of rowers")
	}

	got, err := Suggest(g, "p0", want)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got.Training, want.Training) {
		t.Fatalf("training %+v, want %+v", got.Training, want.Training)
	}
}

// lineupBrain is a brain with rowers of the given gender and age, strongest first, at a
// competition with the given races.
func lineupBrain(races []engine.RaceSpec, rowers ...engine.RowerView) (*brain, *compModel) {
	for i := range rowers {
		rowers[i].ID = string(rune('a' + i))
		rowers[i].Stats = engine.Stats{engine.StatTechnik: 100 - i}
	}

	b := &brain{me: &engine.PlayerSummary{ID: "p0", Rowers: rowers}, noise: map[string]float64{}}

	return b, &compModel{races: races, weights: map[engine.Stat]float64{engine.StatTechnik: 1}}
}

func testRace(id string, seats int) engine.RaceSpec {
	return engine.RaceSpec{
		ID: id, Class: engine.BoatErgo, Seats: seats,
		Ages:    []engine.AgeGroup{"kinder", "junioren"},
		Genders: []engine.Gender{engine.GenderF, engine.GenderM},
	}
}

func checkEntries(t *testing.T, got []engine.Entry, want ...engine.Entry) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries\n%+v, want\n%+v", got, want)
	}
}

func TestAutoLineupKeepsDraft(t *testing.T) {
	t.Parallel()

	mk := engine.RowerView{Gender: engine.GenderM, Age: "kinder"}
	mj := engine.RowerView{Gender: engine.GenderM, Age: "junioren"}
	wk := engine.RowerView{Gender: engine.GenderF, Age: "kinder"}
	wj := engine.RowerView{Gender: engine.GenderF, Age: "junioren"}

	t.Run("seats and reservation", func(t *testing.T) {
		t.Parallel()

		b, c := lineupBrain([]engine.RaceSpec{testRace("four", 4), testRace("pair", 2)}, mk, mk, mk, mk, mk, mk)
		checkEntries(t, b.autoLineup(c, []engine.Entry{{RaceID: "pair", RowerIDs: []string{"", "a"}}}),
			engine.Entry{RaceID: "four", RowerIDs: []string{"c", "d", "e", "f"}},
			engine.Entry{RaceID: "pair", RowerIDs: []string{"b", "a"}})
	})

	t.Run("mixed keeps the pick", func(t *testing.T) {
		t.Parallel()

		race := testRace("mixed", 2)
		race.Mixed = true
		b, c := lineupBrain([]engine.RaceSpec{race}, mk, mk, mj, wk, wj)
		checkEntries(t, b.autoLineup(c, []engine.Entry{{RaceID: "mixed", RowerIDs: []string{"", "b"}}}),
			engine.Entry{RaceID: "mixed", RowerIDs: []string{"e", "b"}})
	})

	t.Run("mixed gives up an impossible pick", func(t *testing.T) {
		t.Parallel()

		race := testRace("mixed", 2)
		race.Mixed = true
		b, c := lineupBrain([]engine.RaceSpec{race}, mk, mk, wj)
		checkEntries(t, b.autoLineup(c, []engine.Entry{{RaceID: "mixed", RowerIDs: []string{"a", "b"}}}),
			engine.Entry{RaceID: "mixed", RowerIDs: []string{"a", "c"}})
	})

	t.Run("race that cannot be filled frees its rowers", func(t *testing.T) {
		t.Parallel()

		b, c := lineupBrain([]engine.RaceSpec{testRace("four", 4), testRace("single", 1)}, mk, mk)
		checkEntries(t, b.autoLineup(c, []engine.Entry{{RaceID: "four", RowerIDs: []string{"a", "", "", ""}}}),
			engine.Entry{RaceID: "single", RowerIDs: []string{"a"}})
	})

	t.Run("cox stays out of the crew", func(t *testing.T) {
		t.Parallel()

		race := testRace("pair", 2)
		race.Cox = engine.CoxRequired
		b, c := lineupBrain([]engine.RaceSpec{race}, mk, mk, mk, mk)
		checkEntries(t, b.autoLineup(c, []engine.Entry{{RaceID: "pair", RowerIDs: []string{"", ""}, CoxID: "a"}}),
			engine.Entry{RaceID: "pair", RowerIDs: []string{"b", "c"}, CoxID: "a"})
	})
}

func TestKeepTraining(t *testing.T) {
	t.Parallel()

	b, _ := lineupBrain(nil, engine.RowerView{}, engine.RowerView{}, engine.RowerView{})
	alloc := func(id string, n int) engine.TrainingAlloc {
		return engine.TrainingAlloc{RowerID: id, Stat: engine.StatTechnik, Points: n}
	}

	type allocs = []engine.TrainingAlloc

	tests := []struct {
		name             string
		draft, want      allocs
		minRows, maxRows int
	}{
		{"budget", allocs{alloc("a", 7), alloc("b", 7)}, allocs{alloc("a", 7), alloc("b", 3)}, 0, 0},
		{"max rowers", allocs{alloc("a", 1), alloc("b", 1)}, allocs{alloc("a", 1)}, 0, 1},
		{"min rowers", allocs{alloc("a", 9), alloc("b", 1)}, allocs{alloc("a", 8), alloc("b", 1)}, 3, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := b.keepTraining(tt.draft, 10, tt.minRows, tt.maxRows); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("kept %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSuggestIsDeterministic(t *testing.T) {
	t.Parallel()

	for _, kind := range []engine.PhaseKind{engine.PhaseTraining, engine.PhaseRegatta} {
		g := playUntilKind(t, 3, kind, 2)

		a, err := Suggest(g, "p0", engine.Decision{})
		if err != nil {
			t.Fatal(err)
		}

		b, err := Suggest(g, "p0", engine.Decision{})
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

	_, err := Suggest(g, "p0", engine.Decision{})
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

	dec, err := Suggest(g, "p0", engine.Decision{})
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
