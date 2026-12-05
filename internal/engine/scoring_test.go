package engine

import (
	"math"
	"testing"
)

func TestAggregate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode Aggregation
		vals []float64
		want float64
	}{
		{"mean", AggMean, []float64{10, 20, 60}, 30},
		{"median odd", AggMedian, []float64{60, 10, 20}, 20},
		{"median even averages the middle two", AggMedian, []float64{40, 10, 20, 30}, 25},
		{"meanMedian odd", AggMeanMedian, []float64{10, 20, 60}, 25},
		{"meanMedian even", AggMeanMedian, []float64{10, 20, 30, 100}, (40 + 25) / 2.0},
		{"medianMax odd", AggMedianMax, []float64{10, 20, 60}, 40},
		{"medianMax even", AggMedianMax, []float64{10, 20, 30, 100}, (25 + 100) / 2.0},
		{"single value", AggMedianMax, []float64{17}, 17},
		{"empty", AggMean, nil, 0},
	}

	for _, tt := range tests {
		if got := Aggregate(tt.mode, tt.vals); got != tt.want {
			t.Errorf("%s: Aggregate(%s, %v) = %v, want %v", tt.name, tt.mode, tt.vals, got, tt.want)
		}
	}
}

// TestCrewValue checks the per-stat aggregation of rules.json crewAggregation (Kraft mean,
// Geschwindigkeit median, Ausdauer (mean+median)/2, Technik mean, Motivation (median+max)/2) and
// the seats factor; a single sculler scores Σ weight × stat.
func TestCrewValue(t *testing.T) {
	t.Parallel()

	g := newGame(t, 1)

	want := map[Stat]Aggregation{
		StatKraft: AggMean, StatSpeed: AggMedian, StatAusdauer: AggMeanMedian,
		StatTechnik: AggMean, StatMotivation: AggMedianMax,
	}
	for s, m := range want {
		if got := Aggregation(g.d.Rules.CrewAggregation[string(s)]); got != m {
			t.Fatalf("rules.json crewAggregation[%s] = %s, test expects %s", s, got, m)
		}
	}

	weights := map[Stat]float64{StatKraft: 2, StatAusdauer: 1, StatSpeed: 3, StatTechnik: 1, StatMotivation: 1}

	single := Stats{StatKraft: 10, StatAusdauer: 11, StatSpeed: 12, StatTechnik: 13, StatMotivation: 14}
	if got := CrewValue(g.d, weights, []Stats{single}); got != 2*10+11+3*12+13+14 {
		t.Errorf("single sculler %v", got)
	}

	crew := []Stats{
		{StatKraft: 10, StatAusdauer: 10, StatSpeed: 10, StatTechnik: 10, StatMotivation: 10},
		{StatKraft: 20, StatAusdauer: 12, StatSpeed: 30, StatTechnik: 14, StatMotivation: 11},
		{StatKraft: 30, StatAusdauer: 20, StatSpeed: 14, StatTechnik: 18, StatMotivation: 30},
	}
	// Kraft mean 20; Ausdauer (14 + 12) / 2 = 13; Geschwindigkeit median 14; Technik mean 14;
	// Motivation (11 + 30) / 2 = 20.5.
	sum := 2*20 + 13 + 3*14 + 14 + 20.5
	if got := CrewValue(g.d, weights, crew); math.Abs(got-3*sum) > 1e-9 {
		t.Errorf("crew of three %v, want %v", got, 3*sum)
	}

	// The input stats are not modified (medians sort copies).
	if crew[2][StatSpeed] != 14 || crew[1][StatSpeed] != 30 {
		t.Errorf("crew changed: %v", crew)
	}

	if got := CrewValue(g.d, weights, nil); got != 0 {
		t.Errorf("empty crew %v", got)
	}
}

// TestBaseStatWeight checks that every stat counts at every competition: the competition weight
// (0 when missing) plus rules.json baseStatWeight, and that the view shows these weights and the
// aggregation modes.
func TestBaseStatWeight(t *testing.T) {
	t.Parallel()

	g := newGame(t, 2)
	base := g.d.Rules.BaseStatWeight

	if base != 1 {
		t.Fatalf("baseStatWeight = %v, this test expects 1", base)
	}

	for _, id := range []string{"bremen", "drc", "hildesheim"} {
		g.station = g.competitionIndex(id)
		g.openCompetition()
		cs := g.phase.comp

		for _, s := range AllStats {
			if got, want := cs.weights[s], cs.def.Weights[string(s)]+base; got != want {
				t.Errorf("%s: weight %s = %v, want %v", id, s, got, want)
			}
		}

		v := g.View(g.players[0].id)
		if v.Phase.Competition == nil {
			t.Fatalf("%s: no competition view", id)
		}

		cv := v.Phase.Competition
		if len(cv.Weights) != len(AllStats) || cv.Weights[StatKraft] != cs.weights[StatKraft] ||
			cv.CrewAggregation[StatSpeed] != AggMedian || len(cv.CrewAggregation) != len(AllStats) {
			t.Errorf("%s: view weights %v, aggregation %v", id, cv.Weights, cv.CrewAggregation)
		}
	}
}

// TestCrewScoreMatchesEstimate checks a multi-seat crew: scoreEntry's crew part is the rounded
// CrewValue of the effective stats (Siegesmotivation included) and EstimateEntry agrees.
func TestCrewScoreMatchesEstimate(t *testing.T) {
	t.Parallel()

	g := newGame(t, 5)
	pl := testPlayer(g)
	cs := compFor(g, "osnabrueck", "")
	race := cs.race("ergo4x-a-w")

	if race == nil {
		t.Fatal("race missing")
	}

	crew := []*rower{pl.rower("aw1"), pl.rower("aw2"), pl.rower("bw1"), pl.rower("kw1")}
	for i, r := range crew {
		r.stats[StatKraft] = 8 + 4*i
		r.stats[StatSpeed] = 20 - 3*i
		r.stats[StatMotivation] = 10 + i*i
	}

	crew[3].winBonus, crew[3].winLeft = 1, 2

	stats := make([]Stats, len(crew))
	ids := make([]string, len(crew))

	for i, r := range crew {
		stats[i] = r.effectiveStats()
		ids[i] = r.id
	}

	got := g.scoreEntry(cs, *race, raceEntry{pl: pl, rowers: crew})
	if want := int(math.Round(CrewValue(g.d, cs.weights, stats))); got.Crew != want {
		t.Errorf("crew %d, want %d", got.Crew, want)
	}

	g.phase = &phase{comp: cs}
	if est := EstimateEntry(g, pl.id, race.ID, ids, "", "", ""); est != got.Total {
		t.Errorf("EstimateEntry %d, score %d", est, got.Total)
	}
}
