package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ruderspiel/internal/data"
)

func newGame(tb testing.TB, seed uint64) *Game {
	tb.Helper()

	g, err := New(threePlayers(seed))
	if err != nil {
		tb.Fatal(err)
	}

	return g
}

// testClub returns the weakest club of the guest catalogue (guests.json; ties by ID) and skips
// the test without one.
func testClub(tb testing.TB, g *Game) string {
	tb.Helper()

	best := ""
	for id, gc := range g.d.GuestClubs {
		if cur := g.d.GuestClubs[best]; best == "" || gc.Offset < cur.Offset || gc.Offset == cur.Offset && id < best {
			best = id
		}
	}

	if best == "" {
		tb.Skip("no guest clubs in guests.json")
	}

	return best
}

// withGuests turns guest crews on and lets club alone start as guest in every race of cs.
func withGuests(g *Game, cs *compState, club string) {
	g.cfg.Guests = true

	for i := range cs.races {
		cs.races[i].GuestIDs = []string{club}
	}
}

func TestNewDeal(t *testing.T) {
	t.Parallel()

	g := newGame(t, 1)
	seen := map[string]bool{}

	for _, pl := range g.players {
		if len(pl.rowers) != 18 {
			t.Errorf("%s: %d rowers, want 18", pl.id, len(pl.rowers))
		}

		perAge := map[AgeGroup]map[Gender]int{}

		for _, r := range pl.rowers {
			if seen[r.id] {
				t.Errorf("rower %s dealt twice", r.id)
			}

			seen[r.id] = true
			if perAge[r.age] == nil {
				perAge[r.age] = map[Gender]int{}
			}

			perAge[r.age][r.gender]++
		}

		for _, age := range ageOrder {
			want := map[AgeGroup]int{AgeKinder: 4, AgeB: 9, AgeA: 5}[age]
			if perAge[age][GenderF]+perAge[age][GenderM] != want || perAge[age][GenderF] == 0 || perAge[age][GenderM] == 0 {
				t.Errorf("%s: age %s split %v", pl.id, age, perAge[age])
			}
		}

		if len(pl.boats) != 4 || len(pl.trainers) != 2 {
			t.Errorf("%s: %d boats, %d trainers", pl.id, len(pl.boats), len(pl.trainers))
		}
	}

	rowers, boats, trainers := 0, 0, 0

	for _, c := range g.pool {
		switch c.kind() {
		case "rower":
			rowers++
		case "boat":
			boats++
		case "trainer":
			trainers++
		}
	}

	if rowers != 7 || boats != 14 || trainers != 4 {
		t.Errorf("pool = %d rowers, %d boats, %d trainers; want 7/14/4", rowers, boats, trainers)
	}

	if g.CurrentPhase("p1").Kind != PhaseAck {
		t.Errorf("first phase should be the setup ack")
	}
}

// TestDealCityBoats checks that every player gets one named city boat per class (value 1/2/4)
// plus the eight Kraftwerk (8),
// that a short class is filled with copies, and that undealt city boats join the draft pool.
func TestDealCityBoats(t *testing.T) {
	t.Parallel()

	values := map[BoatClass]int{Boat1x: 1, Boat2x: 2, Boat4x: 4, Boat8x: 8}

	for _, tc := range []struct{ players, poolCity int }{{2, 4}, {3, 1}, {4, 0}, {5, 0}} {
		cfg := Config{Seed: 11}
		for i := range tc.players {
			cfg.Players = append(cfg.Players, PlayerConfig{ID: fmt.Sprintf("p%d", i+1)})
		}

		g, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}

		ids := map[string]bool{}

		for _, pl := range g.players {
			got := map[BoatClass]int{}

			for _, b := range pl.boats {
				got[b.class]++

				if b.city != (b.class != Boat8x) || b.value != values[b.class] || b.defID == "" || ids[b.id] {
					t.Errorf("%d players, %s: bad boat %+v", tc.players, pl.id, *b)
				}

				ids[b.id] = true
			}

			if !maps.Equal(got, map[BoatClass]int{Boat1x: 1, Boat2x: 1, Boat4x: 1, Boat8x: 1}) {
				t.Errorf("%d players, %s: boats per class %v", tc.players, pl.id, got)
			}
		}

		city := 0

		for _, c := range g.pool {
			if c.boat != nil && c.boat.city {
				city++
			}
		}

		if city != tc.poolCity {
			t.Errorf("%d players: %d city boats in the pool, want %d", tc.players, city, tc.poolCity)
		}
	}
}

func TestDealByPlayerCount(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		players    int
		perAge     map[AgeGroup]int
		poolRowers int
	}{
		{2, map[AgeGroup]int{AgeKinder: 6, AgeB: 13, AgeA: 7}, 9},
		{3, map[AgeGroup]int{AgeKinder: 4, AgeB: 9, AgeA: 5}, 7},
		{4, map[AgeGroup]int{AgeKinder: 3, AgeB: 4, AgeA: 3}, 21},
		{5, map[AgeGroup]int{AgeKinder: 2, AgeB: 5, AgeA: 3}, 11},
	} {
		cfg := Config{Seed: 7}
		for i := range tc.players {
			cfg.Players = append(cfg.Players, PlayerConfig{ID: fmt.Sprintf("p%d", i+1)})
		}

		g, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}

		for _, pl := range g.players {
			got := map[AgeGroup]int{}
			for _, r := range pl.rowers {
				got[r.age]++
			}

			if !maps.Equal(got, tc.perAge) {
				t.Errorf("%d players, %s: rowers per age %v, want %v", tc.players, pl.id, got, tc.perAge)
			}
		}

		rowers := 0

		for _, c := range g.pool {
			if c.kind() == "rower" {
				rowers++
			}
		}

		if rowers != tc.poolRowers {
			t.Errorf("%d players: %d rowers in the pool, want %d", tc.players, rowers, tc.poolRowers)
		}
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	t.Parallel()

	for _, cfg := range []Config{
		{Players: []PlayerConfig{{ID: "a"}}},
		{Players: []PlayerConfig{{ID: "a"}, {ID: "a"}}},
		{Players: []PlayerConfig{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}, {ID: "f"}}},
	} {
		_, err := New(cfg)
		if err == nil {
			t.Errorf("New(%v) should fail", cfg.Players)
		}
	}
}

func TestRankEntries(t *testing.T) {
	t.Parallel()

	type in struct {
		total    int
		incident IncidentKind
	}
	type want struct {
		place int
		medal Medal
	}

	tests := []struct {
		name string
		in   []in
		want []want // in sorted output order
	}{
		{
			"clear order",
			[]in{{90, ""}, {100, ""}, {80, ""}},
			[]want{{1, MedalGold}, {2, MedalSilver}, {3, ""}},
		},
		{
			"two golds skip silver",
			[]in{{100, ""}, {100, ""}, {90, ""}},
			[]want{{1, MedalGold}, {1, MedalGold}, {3, ""}},
		},
		{
			"shared silver",
			[]in{{100, ""}, {90, ""}, {90, ""}},
			[]want{{1, MedalGold}, {2, MedalSilver}, {2, MedalSilver}},
		},
		{
			"krebs still finishes",
			[]in{{95, IncidentKrebs}, {90, ""}},
			[]want{{1, MedalGold}, {2, MedalSilver}},
		},
		{
			"kentern last, no medal",
			[]in{{200, IncidentKentern}, {90, ""}, {80, ""}},
			[]want{{1, MedalGold}, {2, MedalSilver}, {3, ""}},
		},
		{
			"two capsized share last",
			[]in{{200, IncidentKentern}, {150, IncidentKentern}, {80, ""}},
			[]want{{1, MedalGold}, {2, ""}, {2, ""}},
		},
		{
			"material is DNF",
			[]in{{200, IncidentMaterial}, {90, ""}},
			[]want{{1, MedalGold}, {0, ""}},
		},
		{
			"single capsized starter gets nothing",
			[]in{{100, IncidentKentern}},
			[]want{{1, ""}},
		},
		{
			"single finisher gets gold",
			[]in{{10, ""}},
			[]want{{1, MedalGold}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var es []EntryResult
			for i, x := range tt.in {
				es = append(es, EntryResult{PlayerID: string(rune('a' + i)), Total: x.total, Incident: x.incident})
			}

			rankEntries(es)

			for i, w := range tt.want {
				if es[i].Place != w.place || es[i].Medal != w.medal {
					t.Errorf("entry %d (total %d %s): place %d medal %q, want %d %q",
						i, es[i].Total, es[i].Incident, es[i].Place, es[i].Medal, w.place, w.medal)
				}
			}
		})
	}
}

func TestAwardMedal(t *testing.T) {
	t.Parallel()

	g := newGame(t, 2)
	pl := g.players[0]
	crew := []string{pl.rowers[0].id, pl.rowers[1].id}
	before := []int{pl.rowers[0].stats[StatMotivation], pl.rowers[1].stats[StatMotivation]}
	out := map[string]rowerOutcome{}
	g.awardMedal(EntryResult{PlayerID: pl.id, RowerIDs: crew, Medal: MedalGold, Medals: 2}, Boat2x, out)

	if pl.gold != 2 || g.points(pl) != 4 {
		t.Errorf("2x gold: gold %d points %d, want 2/4 (one medal per crew member)", pl.gold, g.points(pl))
	}

	g.awardMedal(EntryResult{PlayerID: pl.id, RowerIDs: crew[:1], Medal: MedalSilver, Medals: 1}, Boat1x, out)

	if pl.silver != 1 || g.points(pl) != 5 {
		t.Errorf("1x silver must add 1 point")
	}

	for i := range crew {
		if got := pl.rowers[i].stats[StatMotivation]; got != before[i] {
			t.Errorf("crew %d: medal changed the permanent motivation %d -> %d", i, before[i], got)
		}
	}

	// A rower with two outcomes (JTFO race + team) keeps the better medal.
	if out[crew[0]].medal != MedalGold || out[crew[0]].class != Boat2x || out[crew[1]].class != Boat2x {
		t.Errorf("outcomes not recorded: %v", out)
	}

	g.awardMedal(EntryResult{PlayerID: pl.id, RowerIDs: crew, Medal: MedalSilver, Medals: 2}, "", out)
	g.awardMedal(EntryResult{PlayerID: pl.id, RowerIDs: crew, Medal: MedalNone}, "", out)

	if out[crew[1]].medal != MedalGold || out[crew[1]].class != Boat2x {
		t.Errorf("a worse team result must not replace the race outcome: %v", out)
	}
}

// TestWinMotivation plays sequences of competitions (the rower's medal at each, "" = no winning
// placement or no start) and checks the Siegesmotivation afterwards.
func TestWinMotivation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		medals    []Medal
		wantBonus int
		wantLeft  int
	}{
		{"gold gives +1 for 3 competitions", []Medal{MedalGold}, 1, 3},
		{"silver also triggers", []Medal{MedalSilver}, 1, 3},
		{"no medal, no bonus", []Medal{MedalNone}, 0, 0},
		{"two golds do not stack", []Medal{MedalGold, MedalGold}, 1, 3},
		{"gold then silver does not stack", []Medal{MedalGold, MedalSilver}, 1, 3},
		{"one competition used", []Medal{MedalGold, MedalNone}, 1, 2},
		{"two competitions used", []Medal{MedalGold, MedalNone, MedalNone}, 1, 1},
		{"expires after 3 competitions", []Medal{MedalGold, MedalNone, MedalNone, MedalNone}, 0, 0},
		{"stays expired", []Medal{MedalSilver, MedalNone, MedalNone, MedalNone, MedalNone}, 0, 0},
		{"win while active refreshes", []Medal{MedalGold, MedalNone, MedalNone, MedalSilver}, 1, 3},
		{"refresh restarts the countdown", []Medal{MedalGold, MedalNone, MedalGold, MedalNone, MedalNone}, 1, 1},
		{"refreshed bonus expires too", []Medal{MedalGold, MedalNone, MedalGold, MedalNone, MedalNone, MedalNone}, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newGame(t, 3)
			rw, other := g.players[0].rowers[0], g.players[0].rowers[1]
			base := rw.stats[StatMotivation]

			for _, m := range tt.medals {
				out := map[string]rowerOutcome{}
				if m != MedalNone {
					out[rw.id] = rowerOutcome{medal: m, class: Boat1x}
				}

				g.updateWinMotivation(out)
			}

			if rw.winBonus != tt.wantBonus || rw.winLeft != tt.wantLeft {
				t.Errorf("bonus %d left %d, want %d / %d", rw.winBonus, rw.winLeft, tt.wantBonus, tt.wantLeft)
			}

			if rw.stats[StatMotivation] != base {
				t.Errorf("permanent motivation changed: %d -> %d", base, rw.stats[StatMotivation])
			}

			if got, want := rw.stat(StatMotivation), base+tt.wantBonus; got != want {
				t.Errorf("effective motivation %d, want %d", got, want)
			}

			v := rowerView(rw, true)
			if v.Stats[StatMotivation] != base+tt.wantBonus || v.WinMotivation != tt.wantBonus ||
				v.WinMotivationLeft != tt.wantLeft {
				t.Errorf("view motivation %d (+%d, %d left), want %d (+%d, %d left)", v.Stats[StatMotivation],
					v.WinMotivation, v.WinMotivationLeft, base+tt.wantBonus, tt.wantBonus, tt.wantLeft)
			}

			if other.winBonus != 0 || other.winLeft != 0 {
				t.Errorf("rower without a medal got a bonus")
			}
		})
	}
}

// TestWinMotivationScoring checks that an active Siegesmotivation counts in scoring and in
// EstimateEntry exactly like Motivation (weight × bonus).
func TestWinMotivationScoring(t *testing.T) {
	t.Parallel()

	g := newGame(t, 4)
	pl := g.players[0]
	cs := compFor(g, "rvh", WeatherNormal)
	race := cs.race("1x-open-w")

	var rw *rower

	for _, x := range pl.rowers {
		if x.gender == GenderF {
			rw = x
			break
		}
	}

	if rw == nil {
		t.Fatal("no girl")
	}

	tests := []struct {
		name  string
		bonus int
		left  int
	}{
		{"inactive", 0, 0},
		{"active", 1, 2},
	}

	totals := make([]int, 0, len(tests))

	for _, tt := range tests {
		rw.winBonus, rw.winLeft = tt.bonus, tt.left
		totals = append(totals, g.scoreEntry(cs, *race, raceEntry{pl: pl, rowers: []*rower{rw}}).Crew)
	}

	if want := totals[0] + int(cs.weights[StatMotivation]); totals[1] != want {
		t.Errorf("crew with Siegesmotivation %d, want %d (without: %d)", totals[1], want, totals[0])
	}

	// EstimateEntry (bots, UI preview) sees the bonus of the open competition.
	g.phase = &phase{comp: cs}
	rw.winBonus, rw.winLeft = 0, 0
	plain := EstimateEntry(g, pl.id, race.ID, []string{rw.id}, pl.boats[0].id, "", "")
	rw.winBonus, rw.winLeft = 1, 1

	want := plain + int(cs.weights[StatMotivation])
	if got := EstimateEntry(g, pl.id, race.ID, []string{rw.id}, pl.boats[0].id, "", ""); got != want {
		t.Errorf("EstimateEntry with Siegesmotivation %d, want %d", got, want)
	}
}

// TestWinMotivationInSeason plays a season with bots and checks that a crew with a winning
// placement carries the bonus afterwards and that it is never above the rule value.
func TestWinMotivationInSeason(t *testing.T) {
	t.Parallel()

	g := newGame(t, 11)
	wm := g.d.Rules.WinMotivation
	rng := rand.New(rand.NewPCG(11, 77))
	seen := false

	for steps := 0; !g.Over() && steps < 5000; steps++ {
		done := len(g.results)

		for _, pid := range g.Pending() {
			err := g.Submit(pid, autoDecision(g, pid, rng))
			if err != nil {
				t.Fatal(err)
			}
		}

		if len(g.results) == done {
			continue
		}

		// At JTFO only the team row awards medals; its rows per boat carry none.
		for _, rr := range g.results[done].Races {
			for _, e := range rr.Entries {
				pl := g.playerByID(e.PlayerID)
				if pl == nil || e.Medal == MedalNone {
					continue
				}

				for _, id := range e.RowerIDs {
					if r := pl.rower(id); r.winBonus != wm.Value || r.winLeft != wm.Competitions {
						t.Errorf("%s: %s has bonus %d left %d after %s", g.results[done].Name, id, r.winBonus, r.winLeft, e.Medal)
					}

					seen = true
				}
			}
		}

		for _, pl := range g.players {
			for _, r := range pl.rowers {
				if r.winBonus > wm.Value || r.winLeft > wm.Competitions || (r.winBonus > 0) != (r.winLeft > 0) {
					t.Fatalf("%s: bad Siegesmotivation +%d / %d", r.id, r.winBonus, r.winLeft)
				}
			}
		}
	}

	if !seen {
		t.Error("no winning placement in a whole season")
	}
}

func TestIncidentDistribution(t *testing.T) {
	t.Parallel()

	const n = 400000
	counts := map[IncidentKind]int{}

	for seed := range uint64(20) {
		rng := newRNG(seed)
		for range n / 20 {
			counts[rollIncident(rng, 20, 30, 150)]++
		}
	}

	want := map[IncidentKind]float64{
		IncidentKentern: 0.02, IncidentMaterial: 0.03, IncidentKrebs: 0.15, IncidentNone: 0.80,
	}
	for k, p := range want {
		got := float64(counts[k]) / n
		if got < p-0.003 || got > p+0.003 {
			t.Errorf("%q: %.4f, want %.3f ± 0.003", k, got, p)
		}
	}
}

func TestIncidentRules(t *testing.T) {
	t.Parallel()

	inc := newGame(t, 3).d.Rules.Incidents
	want := map[int]int{1: 20, 2: 10, 4: 5, 8: 2}

	for seats, k := range want {
		if got := inc.Kentern(seats); got != k {
			t.Errorf("Kentern(%d) = %d ‰, want %d ‰", seats, got, k)
		}
	}

	if inc.Material != 7 || inc.Krebs != 75 {
		t.Errorf("material %d ‰, krebs %d ‰, want 7 / 75", inc.Material, inc.Krebs)
	}

	ks := inc.KrebsScaling
	if ks.TechnikPerSeat != 14 || ks.Min != 10 || ks.Max != 225 || ks.SeatPercent[1] != 100 || ks.SeatPercent[8] != 150 {
		t.Errorf("krebsScaling %+v, want perSeat 14, min 10, max 225, 1x 100 %%, 8x 150 %%", ks)
	}
}

func TestKrebsChance(t *testing.T) {
	t.Parallel()

	ks := data.KrebsScaling{
		SeatPercent: map[int]int{1: 100, 2: 115, 4: 130, 8: 150}, TechnikPerSeat: 14, Min: 20, Max: 450,
	}
	// technik is the crew's weakest Technik (a single sculler's own).
	tests := []struct {
		name                       string
		base, seats, technik, want int
	}{
		{"1x at reference keeps base", 150, 1, 14, 150},
		{"1x half reference doubles", 150, 1, 7, 300},
		{"1x double reference halves", 150, 1, 28, 75},
		{"8x at reference scales by seats", 150, 8, 14, 225},
		{"4x at reference", 150, 4, 14, 195},
		{"8x strong crew", 150, 8, 28, 113},
		{"Technik 0 hits max", 150, 1, 0, 450},
		{"clamped to min", 50, 1, 60, 20},
		{"Ereignis base with weak crew clamped to max", 300, 1, 8, 450},
	}

	for _, tt := range tests {
		if got := krebsChance(tt.base, tt.seats, tt.technik, ks); got != tt.want {
			t.Errorf("%s: krebsChance(%d, %d, %d) = %d, want %d", tt.name, tt.base, tt.seats, tt.technik, got, tt.want)
		}
	}

	// Equally skilled crews: the bigger boat catches more crabs.
	if one, eight := krebsChance(150, 1, 14, ks), krebsChance(150, 8, 14, ks); eight <= one {
		t.Errorf("8x %d ‰ should exceed 1x %d ‰", eight, one)
	}

	// The weakest rower counts: one Technik-7 rower among Technik-28 rowers makes the four as
	// likely to catch a crab as a four of Technik-7 rowers.
	mk := func(tech ...int) []*rower {
		out := make([]*rower, len(tech))
		for i, v := range tech {
			out[i] = &rower{stats: Stats{StatTechnik: v}}
		}

		return out
	}

	if got := minTechnik(mk(28, 7, 28, 28)); got != 7 {
		t.Errorf("minTechnik = %d, want 7", got)
	}

	if got := minTechnik(mk(11)); got != 11 {
		t.Errorf("minTechnik single = %d, want 11", got)
	}

	if mixed, weak := krebsChance(150, 4, minTechnik(mk(28, 7, 28, 28)), ks),
		krebsChance(150, 4, minTechnik(mk(7, 7, 7, 7)), ks); mixed != weak {
		t.Errorf("four with one weak rower %d ‰, all weak %d ‰", mixed, weak)
	}
}

// compFor builds an open competition state for validation tests.
func compFor(g *Game, id string, weather Weather) *compState {
	def := g.d.Competitions[id]

	cs := &compState{def: def, name: def.Name, weights: map[Stat]float64{}, weather: weather}
	for _, r := range g.d.RacesFor(def, len(g.players)) {
		cs.races = append(cs.races, raceSpec(r))
	}

	for st, w := range g.d.StatWeights(def) {
		cs.weights[Stat(st)] = w
	}

	return cs
}

// testPlayer replaces player 0's roster with a controlled one.
func testPlayer(g *Game) *player {
	pl := g.players[0]
	mk := func(id string, age AgeGroup, gender Gender) *rower {
		s := Stats{StatKraft: 10, StatAusdauer: 10, StatSpeed: 10, StatTechnik: 10, StatMotivation: 10}
		return &rower{id: id, name: id, age: age, gender: gender, base: s.clone(), stats: s}
	}
	pl.rowers = []*rower{
		mk("aw1", AgeA, GenderF), mk("aw2", AgeA, GenderF), mk("am1", AgeA, GenderM),
		mk("bw1", AgeB, GenderF), mk("bm1", AgeB, GenderM), mk("bm2", AgeB, GenderM),
		mk("kw1", AgeKinder, GenderF), mk("km1", AgeKinder, GenderM), mk("kw2", AgeKinder, GenderF),
	}

	return pl
}

// TestErgoFourScore checks that an ergo four scores like four ergo singles of the same crew: no
// boat, and the trainer counts per seat. The guest crew also has four rowers and no boat.
func TestErgoFourScore(t *testing.T) {
	t.Parallel()

	g := newGame(t, 3)
	pl := testPlayer(g)
	cs := compFor(g, "osnabrueck", "")
	single, four := cs.race("ergo-a-w"), cs.race("ergo4x-a-w")

	var tr *trainer

	for i := range g.d.Trainers {
		if g.d.Trainers[i].ID == "julian" {
			tr = &trainer{def: &g.d.Trainers[i]}
		}
	}

	if single == nil || four == nil || tr == nil {
		t.Fatal("race or trainer missing")
	}

	crew := []*rower{pl.rower("aw1"), pl.rower("aw2"), pl.rower("bw1"), pl.rower("kw1")}
	got := g.scoreEntry(cs, *four, raceEntry{pl: pl, rowers: crew, trainer: tr})
	sum := 0

	for _, r := range crew {
		sum += g.scoreEntry(cs, *single, raceEntry{pl: pl, rowers: []*rower{r}, trainer: tr}).Total
	}

	// Crew: 4 seats × (Kraft 3 + Motivation 2 + 3 other stats × 1) × 10 (all stats 10);
	// Julian: 4 × 8 plus 2 A rowers × 3, × trainerFactor. Each single rounds its trainer part on
	// its own, so the singles may differ by the rounding of the age bonus.
	trainerWant := g.d.Rules.TrainerPart(8, 4) + int(math.Round(2*3*g.d.Rules.TrainerAgeScale(1)))
	if d := got.Total - sum; d < -2 || d > 2 || got.Crew != 320 || got.Trainer != trainerWant || got.BoatValue != 0 {
		t.Errorf("four = %+v, four singles = %d", got, sum)
	}

	if four.GuestOffset >= 0 {
		t.Errorf("guest offset of the four = %v, want < 0", four.GuestOffset)
	}

	club := testClub(t, g)
	s1, s4 := *single, *four
	s1.GuestIDs, s4.GuestIDs = []string{club}, []string{club}
	s4.GuestOffset = 0 // compare at the same level as the single

	g1 := guestCrews(g.d, true, cs.def, 10, s1, 0)
	g4 := guestCrews(g.d, true, cs.def, 10, s4, 0)

	if len(g1) != 1 || len(g4) != 1 {
		t.Fatalf("guest crews %v, %v", g1, g4)
	}

	if diff := g4[0].Score - 4*g1[0].Score; diff < -2 || diff > 2 { // each total is rounded once
		t.Errorf("guest four %d, guest single %d", g4[0].Score, g1[0].Score)
	}
}

func TestValidateEntries(t *testing.T) {
	t.Parallel()

	g := newGame(t, 3)
	pl := testPlayer(g)
	pl.rowers = append(pl.rowers,
		&rower{id: "bw2", name: "bw2", age: AgeB, gender: GenderF, stats: Stats{}, base: Stats{}})

	tr := pl.trainers[0].def.ID
	b1, b2, b4 := pl.boats[0].id, pl.boats[1].id, pl.boats[2].id
	hild := compFor(g, "hildesheim", WeatherNormal)
	rvb := compFor(g, "rvb", WeatherNormal)
	ergo := compFor(g, "mindoor", "")
	osna := compFor(g, "osnabrueck", "")
	jtfo := compFor(g, "jtfo", WeatherNormal)
	schiller := compFor(g, "schillerschule", WeatherNormal)

	tests := []struct {
		name    string
		cs      *compState
		trainer string
		entries []Entry
		errPart string // "" = valid
	}{
		{"valid single", hild, tr, []Entry{{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b1}}, ""},
		{"valid two races", hild, tr, []Entry{
			{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b1},
			{RaceID: "2x-a-w", RowerIDs: []string{"aw2", "bw1"}, BoatID: b2},
		}, ""},
		{"no entries no trainer", hild, "", nil, ""},
		{
			"trainer required", hild, "",
			[]Entry{{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b1}},
			"err.trainerRequired",
		},
		{"foreign trainer", hild, "nobody", nil, "err.trainerNotOwned"},
		{"unknown race", hild, tr, []Entry{{RaceID: "nope", RowerIDs: []string{"aw1"}, BoatID: b1}}, "err.unknownRace"},
		{"wrong age", hild, tr, []Entry{{RaceID: "1x-a-w", RowerIDs: []string{"bw1"}, BoatID: b1}}, "err.rowerAge"},
		{"row up in crew boat", hild, tr, []Entry{{RaceID: "2x-a-w", RowerIDs: []string{"aw1", "bw1"}, BoatID: b2}}, ""},
		{"wrong gender", hild, tr, []Entry{{RaceID: "1x-a-w", RowerIDs: []string{"am1"}, BoatID: b1}}, "err.rowerGender"},
		{
			"wrong seats", hild, tr,
			[]Entry{{RaceID: "2x-a-w", RowerIDs: []string{"aw1"}, BoatID: b2}},
			"err.raceSeats{count=1 race=data.race.hildesheim.2x-a-w.name seats=2}",
		},
		{"rower twice", hild, tr, []Entry{
			{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b1},
			{RaceID: "2x-a-w", RowerIDs: []string{"aw1", "aw2"}, BoatID: b2},
		}, "err.rowerTwice"},
		{"boat twice", hild, tr, []Entry{
			{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b1},
			{RaceID: "1x-a-m", RowerIDs: []string{"am1"}, BoatID: b1},
		}, "err.boatTwice"},
		{"race twice", hild, tr, []Entry{
			{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b1},
			{RaceID: "1x-a-w", RowerIDs: []string{"aw2"}, BoatID: b1},
		}, "err.raceTwice"},
		{"wrong boat class", hild, tr, []Entry{{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b2}}, "err.boatClass"},
		{"missing boat", schiller, tr, []Entry{{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}}}, "err.boatRequired"},
		{"hildesheim loan boats", hild, tr, []Entry{
			{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: b1},
			{RaceID: "1x-a-m", RowerIDs: []string{"am1"}},
			{RaceID: "2x-a-w", RowerIDs: []string{"aw2", "bw1"}, BoatID: b2},
			{RaceID: "2x-b-m", RowerIDs: []string{"bm1", "km1"}},
		}, ""},
		{"foreign boat", hild, tr, []Entry{{RaceID: "1x-a-w", RowerIDs: []string{"aw1"}, BoatID: "ice-man"}}, "NotOwned"},
		{"foreign rower", hild, tr, []Entry{
			{RaceID: "1x-a-w", RowerIDs: []string{"michel-a"}, BoatID: b1},
		}, "NotOwned"},
		{"ergo no boat", ergo, tr, []Entry{{RaceID: "ergo-kinder-w", RowerIDs: []string{"kw1"}}}, ""},
		{"ergo with boat", ergo, tr, []Entry{
			{RaceID: "ergo-kinder-w", RowerIDs: []string{"kw1"}, BoatID: b1},
		}, "err.noOwnBoat"},
		{"ergo four, B rows up", osna, tr, []Entry{
			{RaceID: "ergo4x-a-w", RowerIDs: []string{"aw1", "aw2", "bw1", "bw2"}},
		}, ""},
		{"ergo single, B may not row up", osna, tr, []Entry{{RaceID: "ergo-a-w", RowerIDs: []string{"bw1"}}}, "err.rowerAge"},
		{"ergo four, no Kinder in A", osna, tr, []Entry{
			{RaceID: "ergo4x-a-w", RowerIDs: []string{"aw1", "aw2", "bw1", "kw1"}},
		}, "err.rowerAge"},
		{"ergo four wrong seats", osna, tr, []Entry{{RaceID: "ergo4x-a-w", RowerIDs: []string{"aw1"}}}, "err.raceSeats"},
		{"ergo four with boat", osna, tr, []Entry{
			{RaceID: "ergo4x-a-w", RowerIDs: []string{"aw1", "aw2", "bw1", "bw2"}, BoatID: b4},
		}, "err.noOwnBoat"},
		{"ergo single and four", osna, tr, []Entry{
			{RaceID: "ergo-a-w", RowerIDs: []string{"aw1"}},
			{RaceID: "ergo4x-a-w", RowerIDs: []string{"aw1", "aw2", "bw1", "bw2"}},
		}, "err.rowerTwice"},
		{"no ergo fours at the Mindoor-Cup", ergo, tr, []Entry{
			{RaceID: "ergo4x-a-w", RowerIDs: []string{"aw1", "aw2", "bw1", "bw2"}},
		}, "err.unknownRace"},
		{"mixed ok", rvb, tr, []Entry{
			{RaceID: "mixed-4x", RowerIDs: []string{"aw1", "am1", "bw1", "kw1"}, BoatID: b4},
		}, ""},
		{"mixed one gender", rvb, tr, []Entry{
			{RaceID: "mixed-4x", RowerIDs: []string{"aw1", "aw2", "bw1", "kw1"}, BoatID: b4},
		}, "err.mixed"},
		{"mixed one age", rvb, tr, []Entry{
			{RaceID: "mixed-4x", RowerIDs: []string{"bw1", "bm1", "bm2", "bm1"}, BoatID: b4},
		}, "err.rowerTwice"},
		{"mixed same age", compFor(g, "rvb", WeatherNormal), tr, []Entry{
			{RaceID: "mixed-4x", RowerIDs: []string{"aw1", "aw2", "am1", "am1"}, BoatID: b4},
		}, "err.rowerTwice"},
		{"eight without boat", rvb, tr, []Entry{{
			RaceID:   "mixed-8x",
			RowerIDs: []string{"aw1", "aw2", "am1", "bw1", "bm1", "bm2", "kw1", "km1"},
			CoxID:    "kw2",
		}}, ""},
		{"jtfo loan boats", jtfo, tr, []Entry{
			{RaceID: "jtfo-1-2x", RowerIDs: []string{"aw1", "am1"}, BoatID: b2},
			{RaceID: "jtfo-3-2x", RowerIDs: []string{"bw1", "bm1"}},
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := g.validateEntries(pl, tt.cs, tt.trainer, tt.entries)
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
	// Mixed with two genders but a single age group.
	err := g.validateEntries(pl, rvb, tr, []Entry{
		{RaceID: "mixed-4x", RowerIDs: []string{"bw1", "bw2", "bm1", "bm2"}, BoatID: b4},
	})
	if err == nil || !strings.Contains(err.Error(), "err.mixed") {
		t.Errorf("single-age mixed crew accepted: %v", err)
	}
}

func TestValidateTraining(t *testing.T) {
	t.Parallel()

	g := newGame(t, 4)
	pl := testPlayer(g)
	training := &phase{points: 10}
	camp := &phase{points: 30, maxRowers: 5}
	alloc := func(id string, s Stat, p int) TrainingAlloc { return TrainingAlloc{RowerID: id, Stat: s, Points: p} }

	tests := []struct {
		name    string
		p       *phase
		allocs  []TrainingAlloc
		errPart string
	}{
		{"exact", training, []TrainingAlloc{
			alloc("aw1", StatKraft, 4), alloc("bw1", StatTechnik, 3), alloc("kw1", StatSpeed, 3),
		}, ""},
		{"too few", training, []TrainingAlloc{alloc("aw1", StatKraft, 9)}, "err.trainTotal{points=10"},
		{"too many", training, []TrainingAlloc{alloc("aw1", StatKraft, 11)}, "err.trainTotal{points=10"},
		{"negative", training, []TrainingAlloc{
			alloc("aw1", StatKraft, 8), alloc("am1", StatKraft, 4), alloc("aw2", StatKraft, -2),
		}, "err.trainPositive"},
		// 2 × 6148914691236517206 + 6148914691236517214 wraps around to exactly 10.
		{"overflow wrap", training, []TrainingAlloc{
			alloc("aw1", StatKraft, 6148914691236517206), alloc("aw2", StatKraft, 6148914691236517206),
			alloc("am1", StatKraft, 6148914691236517214),
		}, "err.trainTotal{points=10"},
		{"bad stat", training, []TrainingAlloc{alloc("aw1", "magie", 10)}, "err.unknownStat"},
		{"motivation", training, []TrainingAlloc{
			alloc("aw1", StatKraft, 9), alloc("aw1", StatMotivation, 1),
		}, "err.trainMotivation"},
		{"camp motivation", camp, []TrainingAlloc{alloc("aw1", StatMotivation, 30)}, "err.trainMotivation"},
		{"foreign rower", training, []TrainingAlloc{alloc("michel-a", StatKraft, 10)}, "NotOwned"},
		{"camp five rowers", camp, []TrainingAlloc{
			alloc("aw1", StatKraft, 6), alloc("aw2", StatKraft, 6), alloc("am1", StatKraft, 6),
			alloc("bw1", StatKraft, 6), alloc("bm1", StatKraft, 6),
		}, ""},
		{"camp six rowers", camp, []TrainingAlloc{
			alloc("aw1", StatKraft, 5), alloc("aw2", StatKraft, 5), alloc("am1", StatKraft, 5),
			alloc("bw1", StatKraft, 5), alloc("bm1", StatKraft, 5), alloc("bm2", StatKraft, 5),
		}, "err.campMaxRowers{count=6 maxRowers=5}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := g.validateTraining(pl, tt.p, tt.allocs)
			if (err == nil) != (tt.errPart == "") || (err != nil && !strings.Contains(err.Error(), tt.errPart)) {
				t.Fatalf("err = %v, want %q", err, tt.errPart)
			}
		})
	}

	g.applyTraining(pl, []TrainingAlloc{alloc("aw1", StatKraft, 4), alloc("aw1", StatKraft, 2)})

	if pl.rower("aw1").stats[StatKraft] != 16 {
		t.Errorf("training not applied: %d", pl.rower("aw1").stats[StatKraft])
	}
}

// eventFixture is the game and player shared by the TestEventEffects steps.
type eventFixture struct {
	g  *Game
	pl *player
}

// Subtests share one game and its RNG and run in order on purpose.
//
//nolint:paralleltest,tparallel // see above
func TestEventEffects(t *testing.T) {
	t.Parallel()

	g := newGame(t, 5)
	fixture := eventFixture{g: g, pl: testPlayer(g)}

	steps := []struct {
		name string
		run  func(*testing.T, eventFixture)
	}{
		{"phoenix raises the weakest", eventPhoenixWeakest},
		{"phoenix tie picks one tied stat", eventPhoenixTie},
		{"verdopplung doubles the best", eventVerdopplung},
		{"stat event", eventStat},
		{"seelenzwilling links a same-gender, same-age partner", eventSeelenzwillingLinks},
		{"seelenzwilling mirrors one training", eventSeelenzwillingMirrors},
		{"seelenzwilling falls back to the same gender", eventSeelenzwillingFallback},
		{"wachstum grows the best stat at training", eventWachstumGrows},
		{"wachstum skips motivation", eventWachstumSkipsMotivation},
		{"tausch queues a swap phase", eventTausch},
		{"wetter event bonus only in bad weather", eventWetter},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) { s.run(t, fixture) })
	}
}

func eventPhoenixWeakest(t *testing.T, f eventFixture) {
	t.Helper()

	r := f.pl.rower("aw1")
	r.stats = Stats{StatKraft: 20, StatAusdauer: 7, StatSpeed: 15, StatTechnik: 12, StatMotivation: 9}
	f.g.applyEvent(f.pl, r, f.g.d.EventType("phoenix"))

	if r.stats[StatAusdauer] != 12 || r.event == nil || r.event.def.Type != "phoenix" {
		t.Errorf("stats %v", r.stats)
	}
}

func eventPhoenixTie(t *testing.T, f eventFixture) {
	t.Helper()

	r := f.pl.rower("aw2")
	r.stats = Stats{StatKraft: 5, StatAusdauer: 5, StatSpeed: 15, StatTechnik: 12, StatMotivation: 9}
	f.g.applyEvent(f.pl, r, f.g.d.EventType("phoenix"))

	if (r.stats[StatKraft] != 10) != (r.stats[StatAusdauer] == 10) || r.stats.sum() != 51 {
		t.Errorf("stats %v", r.stats)
	}
}

func eventVerdopplung(t *testing.T, f eventFixture) {
	t.Helper()

	r := f.pl.rower("am1")
	r.stats = Stats{StatKraft: 20, StatAusdauer: 7, StatSpeed: 15, StatTechnik: 12, StatMotivation: 9}
	f.g.applyEvent(f.pl, r, f.g.d.EventType("verdopplung"))

	if r.stats[StatKraft] != 40 {
		t.Errorf("stats %v", r.stats)
	}
}

func eventStat(t *testing.T, f eventFixture) {
	t.Helper()

	r := f.pl.rower("bw1")
	before := r.stats[StatTechnik]
	f.g.applyEvent(f.pl, r, f.g.d.EventType("technik"))

	if r.stats[StatTechnik] != before+8 {
		t.Errorf("technik %d", r.stats[StatTechnik])
	}
}

func eventSeelenzwillingLinks(t *testing.T, f eventFixture) {
	t.Helper()

	rw := f.pl.rower("bm1")
	n := len(f.pl.rowers)
	f.g.applyEvent(f.pl, rw, f.g.d.EventType("seelenzwilling"))

	if len(f.pl.rowers) != n {
		t.Fatalf("seelenzwilling added a rower")
	}

	// bm2 is the only other B-junior man in the test team.
	if p := rw.event.partner; p == nil || p.id != "bm2" {
		t.Fatalf("partner %+v, want bm2", p)
	}
}

func eventSeelenzwillingMirrors(t *testing.T, f eventFixture) {
	t.Helper()

	g, pl := f.g, f.pl
	rw, partner := pl.rower("bm1"), pl.rower("bm2")
	rw.stats = Stats{StatKraft: 10, StatAusdauer: 10, StatSpeed: 10, StatTechnik: 10, StatMotivation: 10}
	partner.stats = Stats{StatKraft: 10, StatAusdauer: 10, StatSpeed: 10, StatTechnik: 10, StatMotivation: 10}

	// A training without the pair leaves the card unspent.
	g.applyTraining(pl, []TrainingAlloc{{RowerID: "aw1", Stat: StatKraft, Points: 10}})

	if rw.event.spent || partner.stats[StatKraft] != 10 {
		t.Fatalf("card spent %v, partner kraft %d", rw.event.spent, partner.stats[StatKraft])
	}

	// Training the partner also trains the holder, and vice versa.
	g.applyTraining(pl, []TrainingAlloc{
		{RowerID: "bm2", Stat: StatKraft, Points: 4},
		{RowerID: "bm1", Stat: StatTechnik, Points: 6},
	})

	want := Stats{StatKraft: 14, StatAusdauer: 10, StatSpeed: 10, StatTechnik: 16, StatMotivation: 10}
	if !reflect.DeepEqual(rw.stats, want) || !reflect.DeepEqual(partner.stats, want) {
		t.Fatalf("holder %v, partner %v, want both %v", rw.stats, partner.stats, want)
	}

	if !rw.event.spent {
		t.Fatalf("card not spent")
	}

	// Only one training is mirrored.
	g.applyTraining(pl, []TrainingAlloc{{RowerID: "bm1", Stat: StatKraft, Points: 5}})

	if partner.stats[StatKraft] != 14 {
		t.Errorf("second training mirrored: partner kraft %d", partner.stats[StatKraft])
	}
}

// eventSeelenzwillingFallback uses a fresh game, not the shared fixture.
func eventSeelenzwillingFallback(t *testing.T, _ eventFixture) {
	t.Helper()

	g2 := newGame(t, 5)
	pl2 := testPlayer(g2)
	rw := pl2.rower("km1")
	g2.applyEvent(pl2, rw, g2.d.EventType("seelenzwilling"))

	if p := rw.event.partner; p == nil || p.gender != rw.gender || p == rw {
		t.Errorf("partner %+v, want another man", p)
	}
}

func eventWachstumGrows(t *testing.T, f eventFixture) {
	t.Helper()

	r := f.pl.rower("km1")
	r.stats = Stats{StatKraft: 8, StatAusdauer: 10, StatSpeed: 9, StatTechnik: 12, StatMotivation: 9}
	f.g.applyEvent(f.pl, r, f.g.d.EventType("wachstum"))
	f.g.applyTraining(f.pl, []TrainingAlloc{{RowerID: "kw1", Stat: StatKraft, Points: 10}})

	if r.stats[StatTechnik] != 14 {
		t.Errorf("wachstum: technik %d, want 14", r.stats[StatTechnik])
	}
}

func eventWachstumSkipsMotivation(t *testing.T, f eventFixture) {
	t.Helper()

	r := f.pl.rower("kw1")
	r.stats = Stats{StatKraft: 8, StatAusdauer: 10, StatSpeed: 9, StatTechnik: 12, StatMotivation: 30}
	f.g.applyEvent(f.pl, r, f.g.d.EventType("wachstum"))
	f.g.applyTraining(f.pl, []TrainingAlloc{{RowerID: "aw1", Stat: StatKraft, Points: 10}})

	if r.stats[StatTechnik] != 14 || r.stats[StatMotivation] != 30 {
		t.Errorf("wachstum: technik %d, motivation %d, want 14 / 30", r.stats[StatTechnik], r.stats[StatMotivation])
	}
}

func eventTausch(t *testing.T, f eventFixture) {
	t.Helper()

	g, pl := f.g, f.pl
	rw := pl.rower("kw2")
	rw.stats = Stats{StatKraft: 8, StatAusdauer: 10, StatSpeed: 9, StatTechnik: 12, StatMotivation: 9}
	g.applyEvent(pl, rw, g.d.EventType("tausch"))

	if !g.openSwapPhase() {
		t.Fatal("no swap phase")
	}

	pv := g.CurrentPhase(pl.id)
	if pv.Kind != PhaseEventSwap || pv.SwapRowerID != "kw2" || pv.Waiting {
		t.Fatalf("phase %+v", pv)
	}

	if other := g.CurrentPhase(g.players[1].id); !other.Waiting {
		t.Errorf("other player must wait")
	}

	err := g.Submit(pl.id, Decision{PhaseID: pv.ID, Kind: PhaseEventSwap, Swap: &[2]Stat{StatKraft, StatKraft}})
	if err == nil {
		t.Errorf("same-stat swap accepted")
	}

	err = g.Submit(pl.id, Decision{PhaseID: pv.ID, Kind: PhaseEventSwap, Swap: &[2]Stat{StatMotivation, StatTechnik}})
	if err == nil || !strings.Contains(err.Error(), "Motivation") {
		t.Errorf("motivation swap: %v", err)
	}

	err = g.Submit(pl.id, Decision{PhaseID: pv.ID, Kind: PhaseEventSwap, Swap: &[2]Stat{StatKraft, StatTechnik}})
	if err != nil {
		t.Fatal(err)
	}

	if rw.stats[StatKraft] != 12 || rw.stats[StatTechnik] != 8 {
		t.Errorf("swap not applied: %v", rw.stats)
	}
}

func eventWetter(t *testing.T, f eventFixture) {
	t.Helper()

	g, pl := f.g, f.pl
	r := pl.rower("aw1")
	r.event = &eventCard{def: g.d.EventType("wetter")}

	for _, w := range []Weather{WeatherNormal, WeatherRegen} {
		cs := compFor(g, "hildesheim", w)
		er := g.scoreEntry(cs, *cs.race("1x-a-w"), raceEntry{pl: pl, rowers: []*rower{r}})

		want := 0
		if w == WeatherRegen {
			want = 4
		}

		if er.EventBonus != want {
			t.Errorf("weather %s: bonus %d, want %d", w, er.EventBonus, want)
		}
	}
}

func TestMissions(t *testing.T) {
	t.Parallel()

	g := newGame(t, 6)
	pl := testPlayer(g)
	rw := pl.rower("aw1")
	var ms *data.Mission

	for i := range g.d.Missions {
		if g.d.Missions[i].ID == "gold-einer" {
			ms = &g.d.Missions[i]
		}
	}

	rw.event = &eventCard{def: g.d.EventType("mission"), mission: &missionState{def: ms, rower: rw.name}}
	g.station = 2 // Hildesheim
	cs := compFor(g, "hildesheim", WeatherNormal)
	best := rw.stats.bestStat()
	before := rw.stats[best]

	g.checkMissions(cs, map[string]rowerOutcome{"aw1": {medal: MedalGold, class: Boat2x}})

	if rw.event.mission.done {
		t.Fatal("2x gold must not fulfil a 1x mission")
	}

	g.checkMissions(cs, map[string]rowerOutcome{"aw1": {medal: MedalGold, class: Boat1x}})

	if !rw.event.mission.done || rw.stats[best] != before+10 {
		t.Errorf("mission not rewarded: done=%v stat %d", rw.event.mission.done, rw.stats[best])
	}
	// Other players never see the mission text before it resolves.
	r2 := pl.rower("aw2")

	r2.event = &eventCard{def: g.d.EventType("mission"), mission: &missionState{def: ms, rower: r2.name}}
	for _, ps := range g.View(g.players[1].id).Players[0].Rowers {
		if ps.ID == "aw2" && ps.Event.Mission != nil {
			t.Errorf("secret mission visible to opponent")
		}
	}

	for _, ps := range g.View(pl.id).Players[0].Rowers {
		if ps.ID == "aw2" && (ps.Event.Mission == nil || ps.Event.Mission.ID != ms.ID) {
			t.Errorf("owner must see the mission")
		}
	}
}

func TestJTFOTeamScore(t *testing.T) {
	t.Parallel()

	g := newGame(t, 7)
	g.station = g.competitionIndex("jtfo")
	g.openCompetition()

	p := g.phase
	if p.comp == nil || !p.comp.team() || len(p.comp.races) != 3 || p.comp.races[1].Class != Boat4x {
		t.Fatalf("JTFO for 3 players must be variant B (2x+4x+2x), got %+v", p.comp.races)
	}

	withGuests(g, p.comp, testClub(t, g))

	rng := rand.New(rand.NewPCG(1, 2))
	for _, pid := range g.Pending() {
		err := g.Submit(pid, autoDecision(g, pid, rng))
		if err != nil {
			t.Fatal(err)
		}
	}

	res := g.results[len(g.results)-1]

	team := res.Races[len(res.Races)-1]
	if team.RaceID != "team" {
		t.Fatalf("last race should be the team result, got %s", team.RaceID)
	}

	golds := 0

	for _, te := range team.Entries {
		if te.Guest != "" {
			want := 0

			for _, race := range p.comp.races {
				for _, ge := range g.guestEntries(p.comp, race) {
					if ge.Guest == te.Guest {
						want += ge.Total
					}
				}
			}

			if te.Total != want || te.PlayerID != "" {
				t.Errorf("guest team %+v, want total %d", te, want)
			}

			if te.Medal == MedalGold {
				golds++
			}

			continue
		}

		sum := 0

		for _, rr := range res.Races[:len(res.Races)-1] {
			for _, e := range rr.Entries {
				if e.PlayerID == te.PlayerID && e.Incident != IncidentKentern && e.Incident != IncidentMaterial {
					sum += e.Total
				}
			}
		}

		if te.Total != sum {
			t.Errorf("%s: team total %d, want %d", te.PlayerID, te.Total, sum)
		}

		if te.Medal == MedalGold {
			golds++
		}

		if members := len(te.RowerIDs) + len(te.CoxIDs); te.Medal != MedalNone && te.Medals != members {
			t.Errorf("%s: team medal counts %d, want one per team member and cox (%d)", te.PlayerID, te.Medals, members)
		}
	}

	if golds == 0 {
		t.Errorf("no team gold awarded")
	}

	// Every race awards its own medals (guest crew included) and the team medal comes on top.
	medals, want, raceMedals := 0, 0, 0
	for _, pl := range g.players {
		medals += pl.gold + pl.silver
	}

	for _, rr := range res.Races {
		hasGuest := false

		for _, e := range rr.Entries {
			hasGuest = hasGuest || e.Guest != ""

			if e.PlayerID != "" {
				want += e.Medals
				if rr.RaceID != "team" {
					raceMedals += e.Medals
				}
			}
		}

		if !hasGuest {
			t.Errorf("JTFO %s: no guest crew", rr.RaceID)
		}
	}

	if raceMedals == 0 {
		t.Errorf("JTFO races awarded no medals")
	}

	if medals != want {
		t.Errorf("players hold %d medals, races and team row awarded %d", medals, want)
	}
}

func TestEstimateMatchesScore(t *testing.T) {
	t.Parallel()

	g := newGame(t, 8)
	for g.phase.kind != PhaseRegatta {
		rng := rand.New(rand.NewPCG(3, 4))
		for _, pid := range g.Pending() {
			err := g.Submit(pid, autoDecision(g, pid, rng))
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	pl := g.players[0]
	cs := g.phase.comp
	rw := pl.rowers[0]
	var race *RaceSpec

	for i := range cs.races {
		if cs.races[i].Class == Boat1x && cs.races[i].Ages[0] == rw.age && cs.races[i].Genders[0] == rw.gender {
			race = &cs.races[i]
		}
	}

	if race == nil {
		t.Skip("no matching single for the top rower")
	}

	b := pl.boats[0]
	tr := pl.trainers[0]

	want := g.scoreEntry(cs, *race, raceEntry{pl: pl, rowers: []*rower{rw}, boat: b, trainer: tr}).Total
	if got := EstimateEntry(g, pl.id, race.ID, []string{rw.id}, b.id, tr.def.ID, ""); got != want || got == 0 {
		t.Errorf("estimate %d, want %d", got, want)
	}

	if EstimateEntry(g, "nobody", race.ID, []string{rw.id}, b.id, "", "") != 0 {
		t.Errorf("unknown player must estimate 0")
	}
}

func TestStalePhaseAndWrongKind(t *testing.T) {
	t.Parallel()

	g := newGame(t, 9)

	id := g.PhaseID()

	err := g.Submit("p1", Decision{PhaseID: "bogus", Kind: PhaseAck})
	if !errors.Is(err, ErrStalePhase) {
		t.Errorf("want ErrStalePhase, got %v", err)
	}

	err = g.Submit("p1", Decision{PhaseID: id, Kind: PhaseTraining})
	if err == nil {
		t.Errorf("wrong kind accepted")
	}

	err = g.Submit("p1", Decision{PhaseID: id, Kind: PhaseAck})
	if err != nil {
		t.Fatal(err)
	}

	err = g.Submit("p1", Decision{PhaseID: id, Kind: PhaseAck})
	if err == nil {
		t.Errorf("double decision accepted")
	}

	if !g.CurrentPhase("p1").Waiting || g.CurrentPhase("p2").Waiting {
		t.Errorf("waiting flags wrong")
	}

	for _, pid := range []string{"p2", "p3"} {
		err := g.Submit(pid, Decision{PhaseID: id, Kind: PhaseAck})
		if err != nil {
			t.Fatal(err)
		}
	}

	err = g.Submit("p1", Decision{PhaseID: id, Kind: PhaseAck})
	if !errors.Is(err, ErrStalePhase) {
		t.Errorf("old phase id must be stale after advancing, got %v", err)
	}

	if pv := g.CurrentPhase("p1"); pv.Kind != PhaseTraining || pv.Points != 10 {
		t.Errorf("second phase = %+v, want training with 10 points", pv)
	}
}

func TestDraftOrderCatchUp(t *testing.T) {
	t.Parallel()

	g := newGame(t, 10)
	g.station = g.competitionIndex("bremen")
	g.players[0].gold = 3

	g.players[1].silver = 1
	if !g.openDraft() {
		t.Fatal("no draft")
	}

	want := []string{"p3", "p2", "p1"}
	if !reflect.DeepEqual(g.draft.order, want) {
		t.Errorf("order %v, want %v", g.draft.order, want)
	}

	if len(g.draft.offer) != 4 {
		t.Errorf("offer size %d, want 4", len(g.draft.offer))
	}

	pv := g.CurrentPhase("p3")
	if pv.Kind != PhaseDraft || pv.Waiting || !g.CurrentPhase("p1").Waiting {
		t.Fatalf("draft phase view wrong: %+v", pv)
	}

	poolBefore := len(g.pool)

	card := pv.DraftOffer[0].ID

	err := g.Submit("p1", Decision{PhaseID: pv.ID, Kind: PhaseDraft, DraftCardID: card})
	if err == nil {
		t.Errorf("out-of-turn pick accepted")
	}

	err = g.Submit("p3", Decision{PhaseID: pv.ID, Kind: PhaseDraft, DraftCardID: card})
	if err != nil {
		t.Fatal(err)
	}

	if len(g.pool) != poolBefore-1 || len(g.CurrentPhase("p2").DraftOffer) != 3 {
		t.Errorf("pick not removed from pool/offer")
	}
}

func TestReplayIsIdentical(t *testing.T) {
	t.Parallel()

	for _, seed := range []uint64{1, 42, 2026} {
		g := newGame(t, seed)
		playToEnd(t, g, seed)

		rg, err := Replay(g.Config(), g.Decisions())
		if err != nil {
			t.Fatal(err)
		}

		for _, pid := range []string{"p1", "p2", "p3"} {
			a := mustJSON(t, g.View(pid))

			b := mustJSON(t, rg.View(pid))
			if a != b {
				t.Fatalf("seed %d: replayed view for %s differs", seed, pid)
			}
		}

		a := mustJSON(t, g.Results())

		b := mustJSON(t, rg.Results())
		if a != b {
			t.Fatalf("seed %d: results differ", seed)
		}
		// The decision log survives a JSON round trip (what the API persists).
		raw := mustJSON(t, g.Decisions())

		var log []SubmittedDecision

		err = json.Unmarshal([]byte(raw), &log)
		if err != nil {
			t.Fatal(err)
		}

		_, err = Replay(g.Config(), log)
		if err != nil {
			t.Fatalf("seed %d: replay from JSON: %v", seed, err)
		}
	}
	// Same seed, same deal; different seed, different deal.
	a := mustJSON(t, newGame(t, 5).View("p1"))
	b := mustJSON(t, newGame(t, 5).View("p1"))

	c := mustJSON(t, newGame(t, 6).View("p1"))
	if a != b || a == c {
		t.Errorf("deal must depend on the seed only")
	}
}

func TestFullSeasonSmoke(t *testing.T) {
	t.Parallel()

	seeds := 200
	if testing.Short() {
		seeds = 20
	}

	for seed := uint64(1); seed <= uint64(seeds); seed++ {
		g := newGame(t, seed)
		playToEnd(t, g, seed)

		if len(g.Results()) != 13 {
			t.Fatalf("seed %d: %d competitions, want 13", seed, len(g.Results()))
		}

		if len(g.Winners()) == 0 {
			t.Fatalf("seed %d: no winner", seed)
		}

		v := g.View("p1")
		if v.Phase.Kind != PhaseGameOver || len(v.Winners) == 0 || v.Current != 52 {
			t.Fatalf("seed %d: end view %+v", seed, v.Phase)
		}

		for _, pid := range []string{"p1", "p2", "p3"} {
			err := g.Submit(pid, Decision{PhaseID: v.Phase.ID, Kind: PhaseGameOver})
			if err == nil {
				t.Fatalf("decision after game over accepted")
			}
		}
	}
}

func TestOtherPlayerCounts(t *testing.T) {
	t.Parallel()

	for _, np := range []int{2, 4} {
		cfg := Config{Seed: 11}
		for i := range np {
			cfg.Players = append(cfg.Players, PlayerConfig{ID: string(rune('a' + i))})
		}

		g, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}

		playToEnd(t, g, 11)
		jtfo := g.Results()[10]

		wantBoats := map[int]int{2: 3, 4: 3}[np]
		if len(jtfo.Races) != wantBoats+1 {
			t.Errorf("%d players: JTFO has %d races", np, len(jtfo.Races))
		}
	}
}

func TestGuestCrews(t *testing.T) {
	t.Parallel()

	g := newGame(t, 3)
	g.station = g.competitionIndex("bremen")
	g.openCompetition()
	cs := g.phase.comp
	race := *cs.race("4x-b-w")

	gc := g.d.Rules.Guests
	if !gc.Enabled {
		t.Skip("guest crews disabled in rules.json")
	}

	club := testClub(t, g)
	race.GuestIDs = []string{club}

	if got := GuestCrews(g.d, false, cs.def, cs.station, race); got != nil {
		t.Fatalf("guests off: %v", got)
	}

	if ge := g.guestEntries(cs, race); len(ge) != 0 {
		t.Fatalf("game without guests has guest entries %v", ge)
	}

	g.cfg.Guests = true
	crews := GuestCrews(g.d, true, cs.def, cs.station, race)

	// Every stat counts with competition weight + baseStatWeight; all guest rowers are equal, so
	// every crew aggregate is the level.
	wsum := 0.0
	for _, w := range cs.weights {
		wsum += w
	}

	if wsum != 3+5*g.d.Rules.BaseStatWeight {
		t.Fatalf("bremen effective weight sum %v", wsum)
	}

	level := gc.StatLevel["b"] + gc.GrowthPerStation*float64(cs.station) + cs.def.GuestOffset +
		g.d.GuestClubs[club].Offset

	want := math.Round(4*wsum*level) + float64(g.d.Rules.BoatPart(gc.BoatValue, 4))
	if len(crews) != 1 || float64(crews[0].Score) != want || crews[0].Name != g.d.GuestClubs[club].Name {
		t.Fatalf("guest crews %v, want one with score %v", crews, want)
	}

	// A stronger club (real results) has the higher total in the same race.
	strong := race
	strong.GuestIDs = []string{"bessel-rc-minden", club}

	if sc := GuestCrews(g.d, true, cs.def, cs.station, strong); len(sc) != 2 || sc[0].Score <= sc[1].Score {
		t.Errorf("Bessel-RC Minden should beat the weakest club: %v", sc)
	}

	// A lone entry far below the guest crew gets silver, the guest takes first place but no points.
	pl := g.players[0]
	before := g.points(pl)
	ge := g.guestEntries(cs, race)[0]
	es := []EntryResult{{PlayerID: pl.id, Total: int(want) - 50}, ge}
	rankEntries(es)

	for _, e := range es {
		g.awardMedal(e, race.Class, map[string]rowerOutcome{})
	}

	if es[0].Guest == "" || es[0].Place != 1 || es[1].Medal != MedalSilver ||
		g.points(pl) != before+g.d.Rules.MedalPoints.Silver {
		t.Errorf("ranking with guest: %+v, points %d -> %d", es, before, g.points(pl))
	}
}

// mustJSON marshals v for comparisons and fails the test on error.
func mustJSON(tb testing.TB, v any) string {
	tb.Helper()

	raw, err := json.Marshal(v)
	if err != nil {
		tb.Fatal(err)
	}

	return string(raw)
}

func TestSelectionAges(t *testing.T) {
	t.Parallel()

	g := newGame(t, 5)
	pl := testPlayer(g) // 6 Junioren (A/B) and 3 Kinder
	sel := g.d.Rules.Selections["wanderfahrt"]
	p := &phase{count: sel.Count, selection: &sel}

	err := validateSelection(pl, p, []string{"aw1", "aw2", "am1", "bw1", "kw1"})
	if err == nil || !strings.Contains(err.Error(), "err.selectAge") {
		t.Errorf("Kind accepted for the Wanderfahrt: %v", err)
	}

	err = validateSelection(pl, p, []string{"aw1", "aw2", "am1", "bw1", "bm1"})
	if err != nil {
		t.Errorf("five Junioren rejected: %v", err)
	}

	// With only three Junioren, exactly those three must go.
	pl.rowers = pl.rowers[3:] // bw1, bm1, bm2, kw1, km1, kw2

	if got := selectionWant(pl, p); got != 3 {
		t.Errorf("want %d rowers, expected 3", got)
	}

	err = validateSelection(pl, p, []string{"bw1", "bm1", "bm2"})
	if err != nil {
		t.Errorf("all three Junioren rejected: %v", err)
	}
}

func TestComebackBoostForLastPlace(t *testing.T) {
	t.Parallel()

	g := newGame(t, 10)
	if got := g.trailingPlayers(); len(got) != 0 {
		t.Errorf("all level: trailing %v, want nobody", got)
	}

	g.players[0].gold = 2
	g.players[1].silver = 1

	if got := g.trailingPlayers(); !reflect.DeepEqual(got, map[string]bool{"p3": true}) {
		t.Fatalf("trailing %v, want p3", got)
	}

	before := len(g.log)
	g.runEventStation()

	boosted := map[string]int{}

	for _, e := range g.log[before:] {
		if e.Msg.Key == "event.comeback" {
			boosted[e.PlayerID]++
		}
	}

	if !reflect.DeepEqual(boosted, map[string]int{"p3": 1}) {
		t.Errorf("comeback boosts %v, want one for p3", boosted)
	}
}

// TestReciprocalSeelenzwilling checks that two rowers holding Seelenzwilling cards pointing at
// each other mirror one training exactly once, and that both cards are spent by it.
func TestReciprocalSeelenzwilling(t *testing.T) {
	t.Parallel()

	g := newGame(t, 5)
	pl := testPlayer(g)
	holder, partner := pl.rower("bm1"), pl.rower("bm2")
	def := g.d.EventType("seelenzwilling")
	holder.event = &eventCard{def: def, partner: partner}
	partner.event = &eventCard{def: def, partner: holder}

	g.applyTraining(pl, []TrainingAlloc{
		{RowerID: "bm1", Stat: StatKraft, Points: 4},
		{RowerID: "bm2", Stat: StatTechnik, Points: 6},
	})

	want := Stats{StatKraft: 14, StatAusdauer: 10, StatSpeed: 10, StatTechnik: 16, StatMotivation: 10}
	if !reflect.DeepEqual(holder.stats, want) || !reflect.DeepEqual(partner.stats, want) {
		t.Fatalf("bm1 %v, bm2 %v, want both %v", holder.stats, partner.stats, want)
	}

	if !holder.event.spent || !partner.event.spent {
		t.Fatalf("cards spent %v / %v, want both", holder.event.spent, partner.event.spent)
	}

	twinLogs := 0

	for _, e := range g.log {
		if e.Msg.Key == "log.twinTraining" {
			twinLogs++
		}
	}

	if twinLogs != 1 {
		t.Errorf("%d twin log lines, want 1", twinLogs)
	}
}

// TestSkippedDraftKeepsSponsor checks that a draft that does not open (empty pool, no personal
// offer) leaves a pending Sponsor pick for the next draft.
func TestSkippedDraftKeepsSponsor(t *testing.T) {
	t.Parallel()

	g := newGame(t, 10)
	g.station = g.competitionIndex("bremen")

	for _, pl := range g.players {
		pl.isBot = true // no personal offer (Paintrain)
	}

	var sponsor *data.Ereignis

	for i := range g.d.Ereignisse {
		if g.d.Ereignisse[i].Effect == data.EffSponsorPick {
			sponsor = &g.d.Ereignisse[i]
		}
	}

	if sponsor == nil {
		t.Fatal("no sponsor Ereignis in the data")
	}

	g.pending = append(g.pending, sponsor)
	pool := g.pool
	g.pool = nil

	if g.openDraft() {
		t.Fatal("draft opened with an empty pool")
	}

	if !slices.Contains(g.pending, sponsor) {
		t.Fatal("skipped draft consumed the sponsor pick")
	}

	g.pool = pool
	if !g.openDraft() {
		t.Fatal("no draft")
	}

	if n := len(g.draft.order); n != len(g.players)+sponsor.Value {
		t.Errorf("draft order %v, want %d picks", g.draft.order, len(g.players)+sponsor.Value)
	}

	if slices.Contains(g.pending, sponsor) {
		t.Error("sponsor pick not consumed by the opened draft")
	}
}

// TestDecisionLogStripsForeignFields checks that the stored decision keeps only the payload of
// its kind.
func TestDecisionLogStripsForeignFields(t *testing.T) {
	t.Parallel()

	g := newGame(t, 9)
	id := g.PhaseID()
	swap := [2]Stat{StatKraft, StatTechnik}

	err := g.Submit("p1", Decision{
		PhaseID: id, Kind: PhaseAck,
		Training:    []TrainingAlloc{{RowerID: "x", Stat: StatKraft, Points: 1}},
		RowerIDs:    []string{"x"},
		Throws:      []HoopThrows{{RowerID: "x"}},
		Swap:        &swap,
		TrainerID:   "t",
		Entries:     []Entry{{RaceID: "r"}},
		DraftCardID: "c",
	})
	if err != nil {
		t.Fatal(err)
	}

	got := g.decisions[len(g.decisions)-1].Decision
	if want := (Decision{PhaseID: id, Kind: PhaseAck}); !reflect.DeepEqual(got, want) {
		t.Errorf("stored %+v, want %+v", got, want)
	}

	training := Decision{
		PhaseID: "p", Kind: PhaseTraining,
		Training: []TrainingAlloc{{RowerID: "x", Stat: StatKraft, Points: 1}},
		Entries:  []Entry{{RaceID: "r"}}, TrainerID: "t",
	}
	if got := cloneDecision(training); got.Entries != nil || got.TrainerID != "" || len(got.Training) != 1 {
		t.Errorf("training clone %+v", got)
	}

	regatta := Decision{
		PhaseID: "p", Kind: PhaseRegatta, TrainerID: "t",
		Entries: []Entry{{RaceID: "r", RowerIDs: []string{"a"}, CoxID: "c"}}, RowerIDs: []string{"x"},
	}
	if got := cloneDecision(regatta); !reflect.DeepEqual(got, Decision{
		PhaseID: "p", Kind: PhaseRegatta, TrainerID: "t",
		Entries: []Entry{{RaceID: "r", RowerIDs: []string{"a"}, CoxID: "c"}},
	}) {
		t.Errorf("regatta clone %+v", got)
	}
}

func TestRankEntriesMedalsPerRower(t *testing.T) {
	t.Parallel()

	es := []EntryResult{
		{PlayerID: "a", RowerIDs: []string{"1", "2", "3", "4"}, Total: 90},
		{PlayerID: "b", RowerIDs: []string{"5", "6"}, Total: 80},
		{PlayerID: "c", RowerIDs: []string{"7"}, Total: 70},
		{Guest: "g", Total: 95},
	}
	rankEntries(es)

	want := map[string]int{"g": 1, "a": 4, "b": 0, "c": 0}

	for _, e := range es {
		key := e.PlayerID + e.Guest
		if e.Medals != want[key] {
			t.Errorf("%s (place %d, %d rowers): %d medals, want %d", key, e.Place, len(e.RowerIDs), e.Medals, want[key])
		}
	}
}
