package engine

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// TestValidateCox checks the cox rules: required in Kinder fours and the eight, optional in other
// fours, not allowed elsewhere; any own rower may cox, also one rowing or coxing in another race,
// but not one of the same crew.
func TestValidateCox(t *testing.T) {
	t.Parallel()

	g := newGame(t, 3)
	pl := testPlayer(g)

	extra := []struct {
		id     string
		age    AgeGroup
		gender Gender
	}{{"kw3", AgeKinder, GenderF}, {"kw4", AgeKinder, GenderF}, {"bw2", AgeB, GenderF}, {"am2", AgeA, GenderM}}
	for _, e := range extra {
		s := Stats{StatKraft: 10, StatAusdauer: 10, StatSpeed: 10, StatTechnik: 10, StatMotivation: 10}
		pl.rowers = append(pl.rowers, &rower{id: e.id, name: e.id, age: e.age, gender: e.gender, base: s.clone(), stats: s})
	}

	tr := pl.trainers[0].def.ID
	b2, b4 := pl.boats[1].id, pl.boats[2].id
	schiller := compFor(g, "schillerschule", WeatherNormal)
	rvb := compFor(g, "rvb", WeatherNormal)
	kinder4 := []string{"kw1", "kw2", "kw3", "kw4"}
	mixed4 := []string{"aw1", "am1", "bw1", "kw1"}
	eight := []string{"aw1", "aw2", "am1", "bw1", "bm1", "bm2", "kw1", "km1"}

	tests := []struct {
		name    string
		cs      *compState
		entries []Entry
		errPart string
	}{
		{"kinder four needs a cox", schiller, []Entry{
			{RaceID: "4x-kinder-w", RowerIDs: kinder4, BoatID: b4},
		}, "err.coxRequired"},
		{"older cox in a kinder four", schiller, []Entry{
			{RaceID: "4x-kinder-w", RowerIDs: kinder4, BoatID: b4, CoxID: "am1"},
		}, ""},
		{"cox rows in another race", schiller, []Entry{
			{RaceID: "4x-kinder-w", RowerIDs: kinder4, BoatID: b4, CoxID: "aw1"},
			{RaceID: "2x-a-w", RowerIDs: []string{"aw1", "aw2"}, BoatID: b2},
		}, ""},
		{"cox in own crew", schiller, []Entry{
			{RaceID: "4x-kinder-w", RowerIDs: kinder4, BoatID: b4, CoxID: "kw3"},
		}, "err.coxInCrew"},
		{"foreign cox", schiller, []Entry{
			{RaceID: "4x-kinder-w", RowerIDs: kinder4, BoatID: b4, CoxID: "michel-a"},
		}, "err.rowerNotOwned"},
		{"no cox in a double", schiller, []Entry{
			{RaceID: "2x-a-w", RowerIDs: []string{"aw1", "aw2"}, BoatID: b2, CoxID: "bm1"},
		}, "err.coxNotAllowed"},
		{"mixed four without cox", rvb, []Entry{{RaceID: "mixed-4x", RowerIDs: mixed4, BoatID: b4}}, ""},
		{"eight needs a cox", rvb, []Entry{{RaceID: "mixed-8x", RowerIDs: eight}}, "err.coxRequired"},
		{"cox of four and eight", rvb, []Entry{
			{RaceID: "mixed-4x", RowerIDs: []string{"bw2", "am2", "kw3", "kw4"}, BoatID: b4, CoxID: "kw2"},
			{RaceID: "mixed-8x", RowerIDs: eight, CoxID: "kw2"},
		}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := g.validateEntries(pl, tt.cs, tr, tt.entries)
			if tt.errPart == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				return
			}

			var ve *ValidationError
			if err == nil || !errors.As(err, &ve) || !strings.Contains(err.Error(), tt.errPart) {
				t.Fatalf("error %v, want ValidationError containing %q", err, tt.errPart)
			}
		})
	}
}

// TestCoxScore checks the cox part: coxFactor × weighted Technik + Motivation (Siegesmotivation
// included) of the cox, added to the total; other cox stats do not count.
func TestCoxScore(t *testing.T) {
	t.Parallel()

	g := newGame(t, 3)
	pl := testPlayer(g)
	cs := compFor(g, "rvb", WeatherNormal)
	race := *cs.race("mixed-4x")
	crew := []*rower{pl.rower("aw1"), pl.rower("am1"), pl.rower("bw1"), pl.rower("kw1")}

	cox := pl.rower("kw2")
	cox.stats[StatTechnik], cox.stats[StatMotivation], cox.stats[StatKraft] = 13, 7, 99
	cox.winBonus = 1

	plain := g.scoreEntry(cs, race, raceEntry{pl: pl, rowers: crew, boat: pl.boats[2]})
	coxed := g.scoreEntry(cs, race, raceEntry{pl: pl, rowers: crew, boat: pl.boats[2], cox: cox})

	want := int(math.Round(g.d.Rules.CoxFactor *
		(cs.weights[StatTechnik]*13 + cs.weights[StatMotivation]*8)))
	if want == 0 || coxed.Cox != want || coxed.Total != plain.Total+want || plain.Cox != 0 {
		t.Errorf("cox part %d (total %d, plain %d), want %d", coxed.Cox, coxed.Total, plain.Total, want)
	}

	if len(coxed.CoxIDs) != 1 || coxed.CoxIDs[0] != "kw2" || len(coxed.RowerIDs) != 4 {
		t.Errorf("coxed entry rowers %v coxes %v", coxed.RowerIDs, coxed.CoxIDs)
	}
}

// TestCoxMedals checks that a cox wins a medal like a rower: a coxed four five, a coxed eight
// nine, a JTFO team one per member and cox, and the cox gets a medal outcome.
func TestCoxMedals(t *testing.T) {
	t.Parallel()

	es := []EntryResult{
		{PlayerID: "a", RowerIDs: []string{"1", "2", "3", "4"}, CoxIDs: []string{"c"}, Total: 90},
		{PlayerID: "b", RowerIDs: []string{"1", "2", "3", "4", "5", "6", "7", "8"}, CoxIDs: []string{"c"}, Total: 80},
		{PlayerID: "c", RowerIDs: []string{"5", "6", "7", "8"}, Total: 70},
	}
	rankEntries(es)

	if es[0].Medals != 5 || es[1].Medals != 9 || es[2].Medals != 0 {
		t.Errorf("medals %d/%d/%d, want 5/9/0", es[0].Medals, es[1].Medals, es[2].Medals)
	}

	team := map[string]*teamAcc{}
	addToTeam(team, EntryResult{PlayerID: "a", RowerIDs: []string{"1", "2"}, CoxIDs: []string{"1"}, Cox: 3, Total: 50})
	addToTeam(team, EntryResult{
		PlayerID: "a", RowerIDs: []string{"3", "4", "5", "6"}, CoxIDs: []string{"7"}, Cox: 4, Total: 60,
	})

	tr := []EntryResult{team["a"].entry}
	rankEntries(tr)

	if tr[0].Medals != 8 || tr[0].Cox != 7 || tr[0].Total != 110 {
		t.Errorf("team medals %d cox %d total %d, want 8/7/110", tr[0].Medals, tr[0].Cox, tr[0].Total)
	}

	g := newGame(t, 2)
	pl := testPlayer(g)
	out := map[string]rowerOutcome{}
	g.awardMedal(EntryResult{
		PlayerID: pl.id, RowerIDs: []string{"aw1", "aw2", "am1", "bw1"}, CoxIDs: []string{"kw1"},
		Medal: MedalGold, Medals: 5,
	}, Boat4x, out)

	if pl.gold != 5 || out["kw1"].medal != MedalGold || out["kw1"].class != Boat4x {
		t.Errorf("coxed gold: gold %d, cox outcome %+v", pl.gold, out["kw1"])
	}
}
