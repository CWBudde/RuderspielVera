package engine

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"ruderspiel/internal/data"
)

// murderGame opens the first day of a Mörderspiel on the given number of players with the first
// perPlayer rowers of each player on the tour and the very first rower as the murderer.
func murderGame(tb testing.TB, players, perPlayer int) (*Game, *murderState) {
	tb.Helper()

	cfg := Config{Seed: 11}
	for _, id := range []string{"p1", "p2", "p3", "p4", "p5"}[:players] {
		cfg.Players = append(cfg.Players, PlayerConfig{ID: id, Name: id})
	}

	g, err := New(cfg)
	if err != nil {
		tb.Fatal(err)
	}

	sel := g.d.Rules.Selections["wanderfahrt"]
	p := g.newPhase(PhaseSelection, stageNone, g.allPlayerIDs(), Msg{}, Msg{})
	p.selection = &sel

	for _, pl := range g.players {
		var ids []string
		for _, r := range pl.rowers[:perPlayer] {
			ids = append(ids, r.id)
		}

		p.decisions[pl.id] = Decision{RowerIDs: ids}
	}

	if !g.openMurder(p) {
		tb.Fatal("no Mörderspiel")
	}

	m := g.phase.murder
	m.murderers = m.people[:1]

	return g, m
}

// murderDay submits a day: everybody at the first place, the murderer's owner showing the peg or not.
func murderDay(tb testing.TB, g *Game, clip bool, place func(id string) string) {
	tb.Helper()

	m := g.phase.murder

	for _, pid := range g.Pending() {
		dec := Decision{PhaseID: g.PhaseID(), Kind: PhaseMurderDay, ShowClip: clip && pid == m.murderers[0].owner}
		for _, r := range m.living(pid) {
			dec.Places = append(dec.Places, MurderPlace{RowerID: r.id, Place: place(r.id)})
		}

		err := g.Submit(pid, dec)
		if err != nil {
			tb.Fatal(err)
		}
	}
}

func atTheLake(string) string { return "badestelle" }

// murderVotes submits one vote per player in seat order.
func murderVotes(tb testing.TB, g *Game, accused ...string) {
	tb.Helper()

	for i, pid := range g.Pending() {
		err := g.Submit(pid, Decision{PhaseID: g.PhaseID(), Kind: PhaseMurderVote, AccusedID: accused[i]})
		if err != nil {
			tb.Fatal(err)
		}
	}
}

func (m *murderState) idOf(owner string, i int) string { return m.living(owner)[i].id }

func TestMurderStaysSecret(t *testing.T) {
	t.Parallel()

	for seed := range uint64(12) {
		g := newGame(t, seed)
		rng := rand.New(rand.NewPCG(seed, 5))
		seen := false

		for !g.Over() && g.phase.stage != stageMurder {
			if m := g.phase.murder; m != nil {
				seen = true

				checkMurderSecret(t, g, m)
			}

			for _, pid := range g.Pending() {
				err := g.Submit(pid, autoDecision(g, pid, rng))
				if err != nil {
					t.Fatal(err)
				}
			}
		}

		if !seen || g.Over() {
			t.Fatalf("seed %d: no Mörderspiel or no result", seed)
		}

		for _, pid := range g.allPlayerIDs() {
			want := []string{g.phase.murder.murderers[0].id}
			if v := g.CurrentPhase(pid); v.Stage != StageMurder || !slices.Equal(v.Murder.MurdererIDs, want) {
				t.Errorf("seed %d: result for %s hides the murderer", seed, pid)
			}
		}
	}
}

func checkMurderSecret(t *testing.T, g *Game, m *murderState) {
	t.Helper()

	for _, pid := range g.allPlayerIDs() {
		want := []string{}
		if pid == m.murderers[0].owner {
			want = append(want, m.murderers[0].id)
		}

		v := g.View(pid)
		if !slices.Equal(v.Phase.Murder.MurdererIDs, want) {
			t.Fatalf("%s sees murderers %q, want %q", pid, v.Phase.Murder.MurdererIDs, want)
		}

		if v.Phase.Murder.Caught {
			t.Fatal("caught before the end")
		}
	}

	for _, l := range g.log {
		if slices.Contains([]string{"log.murderCaught", "log.murderEscaped", "log.murderRewards"}, l.Msg.Key) {
			t.Fatalf("log tells too much: %v", l.Msg)
		}
	}
}

func TestMurderVictimAtSamePlace(t *testing.T) {
	t.Parallel()

	g, state := murderGame(t, 3, 5)
	near := state.idOf("p2", 3)

	murderDay(t, g, true, func(id string) string {
		if id == state.murderers[0].id || id == near {
			return "zelt"
		}

		return "badestelle"
	})

	if v := state.history[0].VictimIDs; !slices.Equal(v, []string{near}) || state.person(near).out != murderOutClip {
		t.Errorf("victim %q, want %q", v, near)
	}

	// Without the peg, or alone at a place, nobody is out.
	for _, clip := range []bool{false, true} {
		g, state = murderGame(t, 3, 5)
		murderDay(t, g, clip, func(id string) string {
			if clip && id == state.murderers[0].id {
				return "zelt"
			}

			return "badestelle"
		})

		if len(state.history[0].VictimIDs) != 0 || len(state.living("")) != 15 {
			t.Errorf("clip %v: unexpected victim %q", clip, state.history[0].VictimIDs)
		}
	}
}

func TestMurderVoteThreshold(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ players, votes, want int }{
		{2, 1, 1}, {3, 2, 1}, {3, 1, 0}, {4, 2, 1}, {4, 1, 0}, {5, 3, 1}, {5, 2, 0},
	} {
		g, state := murderGame(t, tc.players, 5)
		murderDay(t, g, false, atTheLake)

		// The first votes hit the same innocent, all others one different rower each.
		accused := make([]string, tc.players)
		for i := range accused {
			accused[i] = state.idOf("p2", 0)
			if i >= tc.votes {
				accused[i] = state.idOf("p1", i)
			}
		}

		target := state.person(accused[0])
		murderVotes(t, g, accused...)

		got := 0
		if target.out == murderOutVote {
			got = 1
		}

		if got != tc.want {
			t.Errorf("%d players, %d votes: out %d, want %d", tc.players, tc.votes, got, tc.want)
		}

		if g.phase.kind != PhaseMurderDay || state.day != 2 {
			t.Errorf("want day 2, got %s day %d", g.phase.kind, state.day)
		}
	}
}

func TestMurderCaughtRewards(t *testing.T) {
	t.Parallel()

	g, state := murderGame(t, 3, 5)
	near := state.idOf("p3", 0)

	murderDay(t, g, true, func(id string) string {
		if id == state.murderers[0].id || id == near {
			return "zelt"
		}

		return "badestelle"
	})

	before := g.players[1].rowers[0].stats[StatMotivation]
	murderVotes(t, g, state.murderers[0].id, state.murderers[0].id, state.idOf("p2", 0))

	if g.phase.stage != stageMurder || !g.CurrentPhase("p2").Murder.Caught {
		t.Fatalf("murderer not caught, stage %v", g.phase.stage)
	}

	// Murderer out on day 1; own team mates get no bonus for the vote of their owner; p2 guessed
	// right; p3 guessed wrong and lost one rower on day 1.
	for id, want := range map[string]int{
		state.murderers[0].id: 1, state.idOf("p1", 0): 4, state.idOf("p2", 0): 6, state.idOf("p3", 0): 4, near: 1,
	} {
		if got := state.person(id).reward; got != want {
			t.Errorf("reward of %s (%s) = %d, want %d", id, state.person(id).owner, got, want)
		}
	}

	if got := g.players[1].rowers[0].stats[StatMotivation]; got != before+6 {
		t.Errorf("Motivation %d, want %d", got, before+6)
	}
}

func TestMurderEscapes(t *testing.T) {
	t.Parallel()

	g, m := murderGame(t, 3, 5)
	for range m.rules.Days {
		murderDay(t, g, false, atTheLake)
		murderVotes(t, g, m.idOf("p2", 0), m.idOf("p3", 0), m.murderers[0].id)
	}

	if g.phase.stage != stageMurder || g.phase.murder.view("p2").Caught {
		t.Fatalf("want an escaped murderer, stage %v", g.phase.stage)
	}

	// p3 was right in the last vote although nobody else believed it.
	for id, want := range map[string]int{m.murderers[0].id: 6, m.idOf("p2", 0): 4, m.idOf("p3", 0): 6} {
		if got := m.person(id).reward; got != want {
			t.Errorf("reward of %s = %d, want %d", id, got, want)
		}
	}
}

// TestMurderEndsWithoutInnocents plays with two rowers per player until one innocent is left.
func TestMurderEndsWithoutInnocents(t *testing.T) {
	t.Parallel()

	g, state := murderGame(t, 2, 2)
	murderDay(t, g, true, atTheLake)

	if len(state.living("")) != 3 || g.phase.kind != PhaseMurderVote {
		t.Fatalf("%d living in %s", len(state.living("")), g.phase.kind)
	}

	innocent := state.living("")[1].id
	murderVotes(t, g, innocent, innocent)

	if g.phase.stage != stageMurder {
		t.Fatalf("game goes on with %d living", len(state.living("")))
	}

	// One innocent from the start: over at once, 6 for the murderer (either rower) and 4 for the other.
	g, state = murderGame(t, 2, 1)
	if sum := state.people[0].reward + state.people[1].reward; g.phase.stage != stageMurder || sum != 10 {
		t.Errorf("stage %v, rewards add up to %d", g.phase.stage, sum)
	}
}

func TestMurderOnlyLivingPlayersPlaceRowers(t *testing.T) {
	t.Parallel()

	g, m := murderGame(t, 3, 2)
	for _, p := range m.living("p2") {
		p.out, p.outDay = murderOutVote, 1
	}

	g.openMurderDay(m)

	if got := g.Pending(); !slices.Equal(got, []string{"p1", "p3"}) {
		t.Errorf("day needs %v", got)
	}

	murderDay(t, g, false, atTheLake)

	if got := g.Pending(); !slices.Equal(got, []string{"p1", "p2", "p3"}) {
		t.Errorf("vote needs %v", got)
	}
}

func TestMurderValidation(t *testing.T) {
	t.Parallel()

	g, state := murderGame(t, 3, 2)
	first, second, rival := state.idOf("p2", 0), state.idOf("p2", 1), state.idOf("p3", 0)
	at := func(ids ...string) []MurderPlace {
		out := make([]MurderPlace, 0, len(ids))
		for _, id := range ids {
			out = append(out, MurderPlace{RowerID: id, Place: "zelt"})
		}

		return out
	}

	for name, tc := range map[string]struct {
		dec  Decision
		want string
	}{
		"missing":       {Decision{Places: at(first)}, "err.murderPlaces"},
		"twice":         {Decision{Places: at(first, first)}, "err.murderPlaces"},
		"rival":         {Decision{Places: at(first, second, rival)}, "err.murderPlaces"},
		"unknown place": {Decision{Places: []MurderPlace{{first, "mond"}, {second, "zelt"}}}, "err.murderPlace"},
		"not murderer":  {Decision{Places: at(first, second), ShowClip: true}, "err.murderClip"},
	} {
		err := state.validatePlaces("p2", tc.dec)
		if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}

	state.person(first).out = murderOutClip

	err := state.validatePlaces("p2", Decision{Places: at(second)})
	if err != nil {
		t.Errorf("living rower only: %v", err)
	}

	for _, id := range []string{"", "nobody", first} {
		if state.validateVote(Decision{AccusedID: id}) == nil {
			t.Errorf("vote for %q accepted", id)
		}
	}

	if g.d.Rules.Selections["wanderfahrt"].Effect["motivation"] != 0 {
		t.Error("the Wanderfahrt must not give fixed Motivation as well")
	}
}

func TestMurderLogKeepsOnlyItsFields(t *testing.T) {
	t.Parallel()

	places := []MurderPlace{{"a", "zelt"}}
	dec := Decision{PhaseID: "p", Kind: PhaseMurderDay, Places: places, ShowClip: true, AccusedID: "x", TrainerID: "t"}

	if got := cloneDecision(dec); got.AccusedID != "" || got.TrainerID != "" || !got.ShowClip || len(got.Places) != 1 {
		t.Errorf("day clone %+v", got)
	}

	dec.Kind = PhaseMurderVote
	if got := cloneDecision(dec); got.AccusedID != "x" || got.ShowClip || got.Places != nil {
		t.Errorf("vote clone %+v", got)
	}

	if (&data.Murder{Days: 3, Base: 1, PerEvening: 1, Bonus: 2}).ExpectedMotivation() != 3.5 {
		t.Error("expected Motivation")
	}
}
