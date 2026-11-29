package engine

import (
	"math/rand/v2"
	"strings"
	"testing"

	"ruderspiel/internal/data"
)

// playUntilMiniGame plays with the auto player until a selection with the mini game kind opens.
func playUntilMiniGame(tb testing.TB, seed uint64, kind string) *Game {
	tb.Helper()

	g := newGame(tb, seed)
	rng := rand.New(rand.NewPCG(seed, 77))

	for !g.Over() {
		if mg := g.CurrentPhase("p1").MiniGame; mg != nil && mg.Game == kind {
			return g
		}

		for _, pid := range g.Pending() {
			err := g.Submit(pid, autoDecision(g, pid, rng))
			if err != nil {
				tb.Fatal(err)
			}
		}
	}

	tb.Fatalf("no %s selection", kind)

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

	g.applyMiniGame(pl, h, data.MiniGameHoops, dec)

	for hits, want := range []int{2, 5, 8, 10} {
		id := dec.RowerIDs[hits]
		if got := pl.rower(id).stats[StatMotivation] - before[id]; got != want {
			t.Errorf("%d hits: +%d Motivation, want +%d", hits, got, want)
		}
	}
}

// TestErgoRewards checks the WR5 ergo table: 7 strokes, +6 for none to +14 for all good, and the
// simulated strokes get better with Kraft.
func TestErgoRewards(t *testing.T) {
	t.Parallel()

	g := newGame(t, 5)
	pl := testPlayer(g)
	mg, kind := g.d.Rules.Selections["wr5"].MiniGame()

	if kind != data.MiniGameErgo || mg.Tries() != 7 || mg.Chance.Stat != string(StatKraft) {
		t.Fatalf("wr5 mini game %s %+v", kind, mg)
	}

	dec := Decision{RowerIDs: []string{"aw1", "aw2"}, Throws: []HoopThrows{{"aw1", 7, 0}, {"aw2", 7, 7}}}
	before := []int{pl.rower("aw1").stats[StatMotivation], pl.rower("aw2").stats[StatMotivation]}

	res := g.applyMiniGame(pl, mg, kind, dec)

	if got := pl.rower("aw1").stats[StatMotivation] - before[0]; got != 6 {
		t.Errorf("no good stroke: +%d Motivation, want +6", got)
	}

	if got := pl.rower("aw2").stats[StatMotivation] - before[1]; got != 14 {
		t.Errorf("all strokes good: +%d Motivation, want +14", got)
	}

	if res.Key != "prompt.ergoResult" {
		t.Errorf("result prompt %q", res.Key)
	}

	if weak, strong := mg.ExpectedMotivation(7), mg.ExpectedMotivation(28); weak >= strong || weak < 8 || strong > 13 {
		t.Errorf("expected Motivation Kraft 7: %.2f, Kraft 28: %.2f", weak, strong)
	}
}

func TestHoopsSimulatesMissingThrows(t *testing.T) {
	t.Parallel()

	for seed := range uint64(50) {
		g := newGame(t, seed)
		pl := testPlayer(g)
		h := g.d.Rules.Selections["basketball"].Hoops
		none, two := pl.rower("aw1").stats[StatMotivation], pl.rower("aw2").stats[StatMotivation]

		g.applyMiniGame(pl, h, data.MiniGameHoops, Decision{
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

	rule := &data.MiniGame{Motivation: []int{2, 5, 8, 10}}
	picked := []string{"a", "b"}

	for _, tc := range []struct {
		name   string
		hoops  *data.MiniGame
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

// TestMiniGamePhase submits a mix of played and simulated tries for Korbwurf and ergo, then checks
// the result phase, the step to the next station and that the decision log replays to the same game.
func TestMiniGamePhase(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{data.MiniGameHoops, data.MiniGameErgo} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			testMiniGamePhase(t, kind)
		})
	}
}

func testMiniGamePhase(t *testing.T, kind string) {
	t.Helper()

	g := playUntilMiniGame(t, 4, kind)
	station := g.station
	tries := g.CurrentPhase("p1").MiniGame.Tries
	rng := rand.New(rand.NewPCG(1, 1))

	for _, pid := range g.Pending() {
		d := autoDecision(g, pid, rng)
		if pid == "p1" {
			d.Throws = []HoopThrows{{d.RowerIDs[0], tries, tries}, {d.RowerIDs[1], 1, 0}}
		}

		err := g.Submit(pid, d)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, pid := range []string{"p1", "p2", "p3"} {
		pv := g.CurrentPhase(pid)
		if pv.Kind != PhaseAck || pv.Stage != StageMiniGame || pv.Prompt.Key != "prompt."+kind+"Result" ||
			pv.MiniGame != nil {
			t.Fatalf("%s: unexpected phase after the tries: %+v", pid, pv)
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
