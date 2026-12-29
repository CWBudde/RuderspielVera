package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"ruderspiel/internal/data"
)

func mordConfig(players int, seed uint64) Config {
	cfg := Config{Seed: seed, Mode: ModeMord}
	for i := range players {
		cfg.Players = append(cfg.Players, PlayerConfig{ID: fmt.Sprintf("p%d", i+1)})
	}

	return cfg
}

func newMord(tb testing.TB, players int, seed uint64) (*Game, *murderState) {
	tb.Helper()

	g, err := New(mordConfig(players, seed))
	if err != nil {
		tb.Fatal(err)
	}

	return g, g.phase.murder
}

func TestMordSetup(t *testing.T) {
	t.Parallel()

	for players := data.MinMordPlayers; players <= data.MaxMordPlayers; players++ {
		for seed := range uint64(20) {
			g, state := newMord(t, players, seed)
			setup := g.d.MordSetupFor(players)

			if g.phase.kind != PhaseMurderDay || len(g.Pending()) != players || len(state.murderers) != setup.Murderers {
				t.Fatalf("%d players: %s, pending %v, %d murderers", players, g.phase.kind, g.Pending(), len(state.murderers))
			}

			ids, owners := map[string]bool{}, map[string]bool{}

			for _, p := range state.people {
				ids[p.id] = true

				if r := g.playerByID(p.owner).rower(p.id); r == nil || r.age == AgeKinder {
					t.Errorf("%d players: bad rower %+v", players, *p)
				}
			}

			for _, p := range state.murderers {
				owners[p.owner] = true
			}

			if len(ids) != players*setup.Rowers || len(owners) != setup.Murderers {
				t.Errorf("%d players: %d different rowers, murderers of %d players", players, len(ids), len(owners))
			}
		}
	}
}

func TestMordRejectsBadConfig(t *testing.T) {
	t.Parallel()

	for _, n := range []int{2, 7} {
		_, err := New(mordConfig(n, 1))
		if !errors.Is(err, ErrPlayerCount) {
			t.Errorf("%d players: %v", n, err)
		}
	}

	cfg := mordConfig(3, 1)
	cfg.Mode = "nope"

	_, err := New(cfg)
	if !errors.Is(err, ErrUnknownMode) {
		t.Errorf("unknown mode: %v", err)
	}
}

// TestMordPlaythrough plays whole games: murderers stay secret until exposed, the points add up, and a
// replay of the decision log gives the same game.
func TestMordPlaythrough(t *testing.T) {
	t.Parallel()

	for players := data.MinMordPlayers; players <= data.MaxMordPlayers; players++ {
		for seed := range uint64(30) {
			g, state := newMord(t, players, seed)
			rng := rand.New(rand.NewPCG(seed, 9))

			for !g.Over() {
				checkMordSecret(t, g, state)

				for _, pid := range g.Pending() {
					err := g.Submit(pid, autoDecision(g, pid, rng))
					if err != nil {
						t.Fatalf("%d players, seed %d: %v", players, seed, err)
					}
				}
			}

			checkMordEnd(t, g, state)

			again, err := Replay(g.Config(), g.Decisions())
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(g.View("p1"), again.View("p1")) {
				t.Errorf("%d players, seed %d: replay differs", players, seed)
			}
		}
	}
}

func checkMordSecret(t *testing.T, g *Game, m *murderState) {
	t.Helper()

	for _, pl := range g.players {
		v := g.View(pl.id)

		for _, p := range m.murderers {
			knows := m.murdererOf(pl.id) != nil || p.out != ""
			if slices.Contains(v.Phase.Murder.MurdererIDs, p.id) != knows {
				t.Fatalf("%s knows %v of %s (out %q), want %v", pl.id, v.Phase.Murder.MurdererIDs, p.id, p.out, knows)
			}
		}

		if v.Phase.Murder.Scores != nil || pl.bonus != 0 || v.Phase.Murder.Caught {
			t.Fatal("the scores show before the end")
		}
	}
}

func checkMordEnd(t *testing.T, g *Game, state *murderState) {
	t.Helper()

	view := g.View("p1")
	if view.Mode != ModeMord || view.Phase.Kind != PhaseGameOver ||
		len(view.Phase.Murder.MurdererIDs) != len(state.murderers) {
		t.Fatalf("end: mode %q, %s, murderers %v", view.Mode, view.Phase.Kind, view.Phase.Murder.MurdererIDs)
	}

	for i, sc := range view.Phase.Murder.Scores {
		if sc.PlayerID != view.Players[i].ID || sc.Total != view.Players[i].Points {
			t.Errorf("score %+view, player %s has %d points", sc, view.Players[i].ID, view.Players[i].Points)
		}
	}

	for _, day := range state.history {
		for _, id := range day.VictimIDs {
			if state.isMurderer(state.person(id)) {
				t.Errorf("murderer %s saw a clothes peg", id)
			}
		}
	}

	raw, err := json.Marshal(view)
	if err != nil || len(raw) == 0 {
		t.Fatal(err)
	}
}

// TestMordScores plays one day with two murderers who both strike, then exposes one of them.
func TestMordScores(t *testing.T) {
	t.Parallel()

	g, state := newMord(t, 5, 3)
	first, second := state.murderers[0], state.murderers[1]

	var honest []string

	for _, pid := range g.allPlayerIDs() {
		if state.murdererOf(pid) == nil {
			honest = append(honest, pid)
		}
	}

	victims := []string{state.idOf(honest[0], 0), state.idOf(honest[1], 0)}
	place := func(id string) string {
		switch id {
		case first.id, victims[0]:
			return "zelt"
		case second.id, victims[1]:
			return "bootssteg"
		}

		return "badestelle"
	}

	for _, pid := range g.Pending() {
		dec := Decision{PhaseID: g.PhaseID(), Kind: PhaseMurderDay}
		for _, r := range state.living(pid) {
			dec.Places = append(dec.Places, MurderPlace{RowerID: r.id, Place: place(r.id)})
		}

		err := g.Submit(pid, dec)
		if err != nil {
			t.Fatal(err)
		}
	}

	checkClipPhase(t, g, state)

	for _, pid := range g.Pending() {
		dec := Decision{PhaseID: g.PhaseID(), Kind: PhaseMurderClip}

		switch pid {
		case first.owner:
			dec.ClipIDs = victims[:1]
		case second.owner:
			dec.ClipIDs = victims[1:]
		default: // a look-alike choice must not do anything
			dec.ClipIDs = g.CurrentPhase(pid).Murder.Clip.Candidates[:1]
		}

		err := g.Submit(pid, dec)
		if err != nil {
			t.Fatal(err)
		}
	}

	if got := state.history[0].VictimIDs; len(got) != 2 || !slices.Contains(got, victims[0]) ||
		!slices.Contains(got, victims[1]) {
		t.Fatalf("victims %v, want %v", got, victims)
	}

	for _, pid := range g.Pending() {
		accused := first.id
		if state.murdererOf(pid) != nil {
			accused = victims[0]
			for _, r := range state.living(honest[2]) {
				accused = r.id
			}
		}

		err := g.Submit(pid, Decision{PhaseID: g.PhaseID(), Kind: PhaseMurderVote, AccusedID: accused})
		if err != nil {
			t.Fatal(err)
		}
	}

	if first.out != murderOutVote || g.phase.kind != PhaseMurderDay || state.day != 2 {
		t.Fatalf("first murderer %q, %s day %d; the second one is still free", first.out, g.phase.kind, state.day)
	}

	err := state.validatePlaces(first.owner, Decision{ShowClip: true})
	if err == nil {
		t.Error("an exposed murderer's owner may still show the peg")
	}

	rowers, pts := g.d.MordSetupFor(5).Rowers, state.points
	for pid, want := range map[string]int{
		first.owner:  state.victimPoints,
		second.owner: state.victimPoints + pts.Escaped,
		honest[0]:    (rowers-1)*pts.RowerLeft + pts.RightVote,
		honest[2]:    rowers*pts.RowerLeft + pts.RightVote,
	} {
		if got := state.score(pid).Total; got != want {
			t.Errorf("score of %s = %d, want %d", pid, got, want)
		}
	}
}

// checkClipPhase checks the clothes peg phase: everybody takes part, the places are still secret, and
// a murderer can only pick somebody at the same place.
func checkClipPhase(t *testing.T, g *Game, state *murderState) {
	t.Helper()

	if g.phase.kind != PhaseMurderClip || len(g.Pending()) != len(g.players) || len(state.history) != 0 {
		t.Fatalf("%s, pending %v, %d days known", g.phase.kind, g.Pending(), len(state.history))
	}

	for _, pid := range g.Pending() {
		clip := g.CurrentPhase(pid).Murder.Clip
		if own := state.murdererOf(pid); own != nil && clip.RowerID != own.id {
			t.Errorf("%s chooses for %s, want the murderer", pid, clip.RowerID)
		}

		if state.person(clip.RowerID).owner != pid || len(clip.Candidates) == 0 {
			t.Errorf("%s: bad choice %+v", pid, clip)
		}

		for _, id := range clip.Candidates {
			if placeOn(*state.today, id) != clip.Place {
				t.Errorf("%s may pick %s at another place", pid, id)
			}
		}

		for _, ids := range [][]string{{"nobody"}, {clip.RowerID}, clip.Candidates[:min(clip.Max+1, len(clip.Candidates))]} {
			if len(ids) == 1 && ids[0] == clip.Candidates[0] {
				continue
			}

			if state.validateClip(pid, Decision{ClipIDs: ids}) == nil {
				t.Errorf("%s may pick %v", pid, ids)
			}
		}
	}
}
