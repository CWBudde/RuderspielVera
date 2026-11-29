package engine

import (
	"math/rand/v2"
	"strings"
	"testing"

	"ruderspiel/internal/data"
)

// playUntilHoops plays with the auto player until the Korbwurf selection opens.
func playUntilHoops(tb testing.TB, seed uint64) *Game {
	tb.Helper()

	g := newGame(tb, seed)
	rng := rand.New(rand.NewPCG(seed, 77))

	for !g.Over() {
		if g.CurrentPhase("p1").Hoops != nil {
			return g
		}

		for _, pid := range g.Pending() {
			err := g.Submit(pid, autoDecision(g, pid, rng))
			if err != nil {
				tb.Fatal(err)
			}
		}
	}

	tb.Fatal("no hoops selection")

	return nil
}

func TestHoopsRewards(t *testing.T) {
	t.Parallel()

	g := newGame(t, 5)
	pl := testPlayer(g)
	h := g.d.Rules.Selections["basketball"].Hoops
	before := map[string]int{}
	dec := Decision{RowerIDs: []string{"aw1", "aw2", "am1", "bw1"}}

	for hits, id := range dec.RowerIDs {
		before[id] = pl.rower(id).stats[StatMotivation]
		dec.Throws = append(dec.Throws, HoopThrows{RowerID: id, Thrown: 3, Hits: hits})
	}

	g.applyHoops(pl, h, dec)

	for hits, want := range []int{2, 5, 8, 10} {
		id := dec.RowerIDs[hits]
		if got := pl.rower(id).stats[StatMotivation] - before[id]; got != want {
			t.Errorf("%d hits: +%d Motivation, want +%d", hits, got, want)
		}
	}
}

func TestHoopsSimulatesMissingThrows(t *testing.T) {
	t.Parallel()

	for seed := range uint64(50) {
		g := newGame(t, seed)
		pl := testPlayer(g)
		h := g.d.Rules.Selections["basketball"].Hoops
		none, two := pl.rower("aw1").stats[StatMotivation], pl.rower("aw2").stats[StatMotivation]

		g.applyHoops(pl, h, Decision{
			RowerIDs: []string{"aw1", "aw2"},
			Throws:   []HoopThrows{{RowerID: "aw2", Thrown: 2, Hits: 2}},
		})

		if got := pl.rower("aw1").stats[StatMotivation] - none; got < 2 || got > 10 {
			t.Errorf("seed %d: all simulated: +%d Motivation", seed, got)
		}

		// Two hits are kept; the third throw is simulated.
		if got := pl.rower("aw2").stats[StatMotivation] - two; got != 8 && got != 10 {
			t.Errorf("seed %d: two hits and one simulated throw: +%d Motivation", seed, got)
		}
	}
}

func TestValidateThrows(t *testing.T) {
	t.Parallel()

	rule := &data.Hoops{Motivation: []int{2, 5, 8, 10}}
	picked := []string{"a", "b"}

	for _, tc := range []struct {
		name   string
		hoops  *data.Hoops
		throws []HoopThrows
		want   string
	}{
		{"none", rule, nil, ""},
		{"none without hoops", nil, nil, ""},
		{"partial", rule, []HoopThrows{{"a", 3, 2}, {"b", 1, 0}}, ""},
		{"no hoops here", nil, []HoopThrows{{"a", 1, 1}}, "err.throwsNotAllowed"},
		{"not picked", rule, []HoopThrows{{"c", 1, 1}}, "err.throwsRower"},
		{"twice", rule, []HoopThrows{{"a", 1, 1}, {"a", 1, 1}}, "err.throwsTwice"},
		{"too many throws", rule, []HoopThrows{{"a", 4, 1}}, "err.throwsCount"},
		{"more hits than throws", rule, []HoopThrows{{"a", 1, 2}}, "err.throwsCount"},
		{"negative hits", rule, []HoopThrows{{"a", 1, -1}}, "err.throwsCount"},
		{"negative throws", rule, []HoopThrows{{"a", -1, 0}}, "err.throwsCount"},
	} {
		err := validateThrows(tc.hoops, picked, tc.throws)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.want)
		}
	}
}

// TestHoopsPhase submits a mix of played and simulated throws, then checks the result phase, the
// step to the next station and that the decision log replays to the same game.
func TestHoopsPhase(t *testing.T) {
	t.Parallel()

	g := playUntilHoops(t, 4)
	station := g.station
	rng := rand.New(rand.NewPCG(1, 1))

	for _, pid := range g.Pending() {
		d := autoDecision(g, pid, rng)
		if pid == "p1" {
			d.Throws = []HoopThrows{{d.RowerIDs[0], 3, 3}, {d.RowerIDs[1], 1, 0}}
		}

		err := g.Submit(pid, d)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, pid := range []string{"p1", "p2", "p3"} {
		pv := g.CurrentPhase(pid)
		if pv.Kind != PhaseAck || pv.Stage != StageHoops || pv.Prompt.Key != "prompt.hoopsResult" || pv.Hoops != nil {
			t.Fatalf("%s: unexpected phase after the throws: %+v", pid, pv)
		}
	}

	for _, pid := range g.Pending() {
		err := g.Submit(pid, autoDecision(g, pid, rng))
		if err != nil {
			t.Fatal(err)
		}
	}

	if g.station != station+1 {
		t.Errorf("station %d after the results, want %d", g.station, station+1)
	}

	rg, err := Replay(g.Config(), g.Decisions())
	if err != nil {
		t.Fatal(err)
	}

	if mustJSON(t, g.View("p1")) != mustJSON(t, rg.View("p1")) || mustJSON(t, g.Log()) != mustJSON(t, rg.Log()) {
		t.Error("replay differs")
	}
}
