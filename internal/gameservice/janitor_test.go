package gameservice

import (
	mrand "math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"

	"ruderspiel/internal/engine"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// delStore is a memStore that also supports Delete.
type delStore struct {
	memStore

	deleted []string
}

func (d *delStore) Delete(id string) error {
	delete(d.saved, id)
	d.deleted = append(d.deleted, id)

	return nil
}

func newJanitorService(t *testing.T, store Store, clk *fakeClock) *Service {
	t.Helper()

	s, err := New(Options{
		Decider: SimpleDecider, Store: store, Now: clk.now,
		TurnTimeout: 10 * time.Minute, LobbyMaxAge: 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}

	return s
}

// phaseState returns the current phase ID and pending players.
func phaseState(t *testing.T, s *Service, id string) (string, []string) {
	t.Helper()

	var (
		phase   string
		pending []string
	)

	err := s.WithGame(id, func(g *engine.Game) error {
		phase, pending = g.PhaseID(), g.Pending()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return phase, pending
}

// TestTurnTimeoutTakeover: two humans, nobody decides; before the timeout nothing happens, after
// it the bot decides for them and the game moves on and is saved. A solo game is never touched.
func TestTurnTimeoutTakeover(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	store := &delStore{saved: map[string]Snapshot{}}
	s := newJanitorService(t, store, clk)

	solo := create(t, s, 3)

	seed := uint64(11)

	host, err := s.CreateLobby(CreateLobbyRequest{PlayerName: "Vera", Seats: 2, Seed: &seed})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.JoinLobby(host.Lobby.Code, JoinLobbyRequest{PlayerName: "Max"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.StartLobby(host.GameID, host.Token)
	if err != nil {
		t.Fatal(err)
	}

	phase0, pending0 := phaseState(t, s, host.GameID)
	if len(pending0) == 0 {
		t.Fatal("started game waits on nobody")
	}

	soloPhase, soloPending := phaseState(t, s, solo.GameID)
	saves := len(store.saved[host.GameID].Decisions)

	clk.advance(9 * time.Minute)

	if res := s.Sweep(); res.Takeovers != 0 {
		t.Fatalf("takeover before the timeout: %+v", res)
	}

	clk.advance(2 * time.Minute)

	res := s.Sweep()
	if res.Takeovers == 0 || res.Takeovers > len(pending0) {
		t.Fatalf("takeovers = %d, pending were %v", res.Takeovers, pending0)
	}

	phase1, pending1 := phaseState(t, s, host.GameID)
	if phase1 == phase0 && len(pending1) >= len(pending0) {
		t.Fatalf("game did not move: phase %s pending %v", phase1, pending1)
	}

	if got := len(store.saved[host.GameID].Decisions); got <= saves {
		t.Fatalf("takeover not saved: %d decisions, had %d", got, saves)
	}

	// The new phase starts a fresh clock: an immediate second sweep does nothing.
	if phase1 != phase0 {
		if res := s.Sweep(); res.Takeovers != 0 {
			t.Fatalf("second sweep took over again: %+v", res)
		}
	}

	if p, pend := phaseState(t, s, solo.GameID); p != soloPhase || !slices.Equal(pend, soloPending) {
		t.Fatalf("solo game changed: %s %v -> %s %v", soloPhase, soloPending, p, pend)
	}
}

// TestTurnTimeoutDisabled: TurnTimeout 0 never takes over.
func TestTurnTimeoutDisabled(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}

	s, err := New(Options{Decider: SimpleDecider, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}

	host, err := s.CreateLobby(CreateLobbyRequest{PlayerName: "Vera", Seats: 2})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.StartLobby(host.GameID, host.Token)
	if err != nil {
		t.Fatal(err)
	}

	clk.advance(1000 * time.Hour)

	if res := s.Sweep(); res != (SweepResult{}) {
		t.Fatalf("sweep with janitor options off: %+v", res)
	}
}

// TestStaleLobbyCleanup: an open lobby older than LobbyMaxAge is removed from memory, the code
// map and the store; a started lobby of the same age stays.
func TestStaleLobbyCleanup(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	store := &delStore{saved: map[string]Snapshot{}}
	s := newJanitorService(t, store, clk)

	open, err := s.CreateLobby(CreateLobbyRequest{PlayerName: "Vera", Seats: 3})
	if err != nil {
		t.Fatal(err)
	}

	started, err := s.CreateLobby(CreateLobbyRequest{PlayerName: "Max", Seats: 2})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.StartLobby(started.GameID, started.Token)
	if err != nil {
		t.Fatal(err)
	}

	clk.advance(23 * time.Hour)

	if res := s.Sweep(); res.LobbiesRemoved != 0 {
		t.Fatalf("removed too early: %+v", res)
	}

	clk.advance(2 * time.Hour)

	if res := s.Sweep(); res.LobbiesRemoved != 1 {
		t.Fatalf("LobbiesRemoved = %d, want 1", res.LobbiesRemoved)
	}

	if !slices.Equal(store.deleted, []string{open.GameID}) {
		t.Fatalf("deleted = %v", store.deleted)
	}

	_, err = s.Lobby(open.GameID, open.Token)
	if AsError(err).Status != StatusNotFound {
		t.Fatalf("lobby still reachable: %v", err)
	}

	_, err = s.JoinLobby(open.Lobby.Code, JoinLobbyRequest{PlayerName: "Late"})
	if AsError(err).Msg.Key != "err.lobbyNotFound" {
		t.Fatalf("join after cleanup: %v", err)
	}

	s.mu.RLock()
	_, codeLeft := s.codes[open.Lobby.Code]
	s.mu.RUnlock()

	if codeLeft {
		t.Fatal("join code left behind")
	}

	_, err = s.Lobby(started.GameID, started.Token)
	if err != nil {
		t.Fatalf("started game removed: %v", err)
	}
}

// TestJanitorStartClose: the background janitor starts and stops cleanly (also twice).
func TestJanitorStartClose(t *testing.T) {
	t.Parallel()

	s := newService(t, nil)
	s.StartJanitor(time.Millisecond)
	s.StartJanitor(time.Millisecond)
	time.Sleep(5 * time.Millisecond) // let a few ticks run
	s.Close()
	s.Close()
}

// playToEnd submits human decisions until the game is over.
func playToEnd(t *testing.T, s *Service, cr CreateResponse, seed uint64) {
	t.Helper()

	rng := mrand.New(mrand.NewPCG(seed, 1))

	view := cr.View
	for steps := 0; view.Phase.Kind != engine.PhaseGameOver; steps++ {
		if steps > 2000 {
			t.Fatalf("no game over after %d decisions", steps)
		}

		next, err := s.Submit(cr.GameID, cr.Token, humanDecision(t, s, cr.GameID, rng))
		if err != nil {
			t.Fatal(err)
		}

		view = next
	}
}

// TestFinishedAndIdleGamesRemoved: a finished game goes after FinishedMaxAge without activity, an
// unfinished one only after IdleMaxAge; a decision restarts the idle clock. Removal clears the
// registry, the store and the change counter.
func TestFinishedAndIdleGamesRemoved(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	store := &delStore{saved: map[string]Snapshot{}}

	s, err := New(Options{
		Decider: SimpleDecider, Store: store, Now: clk.now,
		FinishedMaxAge: 7 * 24 * time.Hour, IdleMaxAge: 30 * 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}

	done := create(t, s, 5)
	playToEnd(t, s, done, 5)

	open := create(t, s, 6)

	clk.advance(7*24*time.Hour - time.Minute)

	if res := s.Sweep(); res != (SweepResult{}) {
		t.Fatalf("removed too early: %+v", res)
	}

	clk.advance(2 * time.Minute)

	if res := s.Sweep(); res.GamesRemoved != 1 {
		t.Fatalf("GamesRemoved = %d, want 1", res.GamesRemoved)
	}

	if !slices.Equal(store.deleted, []string{done.GameID}) {
		t.Fatalf("deleted = %v", store.deleted)
	}

	_, err = s.View(done.GameID, done.Token)
	wantStatus(t, err, StatusNotFound)

	s.events.mu.Lock()
	_, versionLeft := s.events.versions[done.GameID]
	s.events.mu.Unlock()

	if versionLeft {
		t.Fatal("change counter of the removed game left behind")
	}

	// A decision on day 20 keeps the open game alive past day 30.
	clk.advance(13 * 24 * time.Hour)

	_, err = s.Submit(open.GameID, open.Token, humanDecision(t, s, open.GameID, mrand.New(mrand.NewPCG(6, 1))))
	if err != nil {
		t.Fatal(err)
	}

	clk.advance(29 * 24 * time.Hour)

	if res := s.Sweep(); res.GamesRemoved != 0 {
		t.Fatalf("active game removed: %+v", res)
	}

	clk.advance(2 * 24 * time.Hour)

	if res := s.Sweep(); res.GamesRemoved != 1 {
		t.Fatalf("idle game not removed: %+v", res)
	}

	if s.Count() != 0 {
		t.Fatalf("Count = %d after removing both games", s.Count())
	}
}

// TestIdleAgeFromSnapshot: a loaded game's idle clock starts at the snapshot's UpdatedAt.
func TestIdleAgeFromSnapshot(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}

	s1 := newService(t, nil)
	cr := create(t, s1, 9)

	snap, err := s1.Export(cr.GameID)
	if err != nil {
		t.Fatal(err)
	}

	snap.UpdatedAt = clk.now().Add(-31 * 24 * time.Hour)

	s2, err := New(Options{Decider: SimpleDecider, Now: clk.now, IdleMaxAge: 30 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s2.Import(snap)
	if err != nil {
		t.Fatal(err)
	}

	if res := s2.Sweep(); res.GamesRemoved != 1 {
		t.Fatalf("GamesRemoved = %d, want 1", res.GamesRemoved)
	}
}

// flakyDecider is SimpleDecider that fails while fail is set.
type flakyDecider struct {
	mu   sync.Mutex
	fail bool
}

func (f *flakyDecider) set(fail bool) {
	f.mu.Lock()
	f.fail = fail
	f.mu.Unlock()
}

func (f *flakyDecider) decide(g *engine.Game, pid string, seat int, rng *mrand.Rand) (engine.Decision, error) {
	f.mu.Lock()
	fail := f.fail
	f.mu.Unlock()

	if fail {
		return engine.Decision{}, errBoom
	}

	return SimpleDecider(g, pid, seat, rng)
}

// waitsOnBot reports whether the live game waits on a bot seat.
func waitsOnBot(t *testing.T, s *Service, id string) bool {
	t.Helper()

	var stuck bool

	err := s.WithGame(id, func(g *engine.Game) error {
		stuck = pendingBotSeat(g) >= 0
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return stuck
}

// TestStuckBotsResumed: a bot error leaves the game saved while waiting on a bot. The janitor
// runs the bots again and saves; importing the stuck snapshot also lets the bots catch up.
func TestStuckBotsResumed(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	store := &delStore{saved: map[string]Snapshot{}}
	dec := &flakyDecider{}

	s, err := New(Options{Decider: dec.decide, Store: store, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}

	cr := create(t, s, 4)
	rng := mrand.New(mrand.NewPCG(4, 1))

	// submit sends a human decision while every bot decision fails.
	submit := func(d engine.Decision) error {
		dec.set(true)
		defer dec.set(false)

		_, err := s.Submit(cr.GameID, cr.Token, d)

		return err
	}

	for steps := 0; ; steps++ {
		if steps > 200 {
			t.Fatal("no bot was ever asked after a human decision")
		}

		err = submit(humanDecision(t, s, cr.GameID, rng))
		if err != nil {
			if AsError(err).Msg.Key != "err.botFailed" {
				t.Fatalf("submit: %v", err)
			}

			break
		}
	}

	if !waitsOnBot(t, s, cr.GameID) {
		t.Fatal("game does not wait on the failed bot")
	}

	stuck := store.saved[cr.GameID]

	// Import into a fresh service: the bots catch up and the result is saved.
	store2 := &memStore{saved: map[string]Snapshot{}}

	s2, err := New(Options{Decider: SimpleDecider, Store: store2})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s2.Import(stuck)
	if err != nil {
		t.Fatal(err)
	}

	if waitsOnBot(t, s2, cr.GameID) {
		t.Fatal("imported game still waits on a bot")
	}

	if got := len(store2.saved[cr.GameID].Decisions); got <= len(stuck.Decisions) {
		t.Fatalf("import did not save the bot moves: %d decisions, stuck at %d", got, len(stuck.Decisions))
	}

	// The janitor resumes the original game.
	if res := s.Sweep(); res.BotsResumed != 1 {
		t.Fatalf("BotsResumed = %d, want 1", res.BotsResumed)
	}

	if waitsOnBot(t, s, cr.GameID) {
		t.Fatal("game still waits on a bot after the sweep")
	}

	if got := len(store.saved[cr.GameID].Decisions); got <= len(stuck.Decisions) {
		t.Fatalf("sweep did not save the bot moves: %d decisions, stuck at %d", got, len(stuck.Decisions))
	}

	if res := s.Sweep(); res.BotsResumed != 0 {
		t.Fatalf("second sweep resumed again: %+v", res)
	}
}

// TestTurnTimeoutNeedsTwoHumans: a lobby game started by the host alone (one human, bots for the
// rest) is never taken over.
func TestTurnTimeoutNeedsTwoHumans(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	s := newJanitorService(t, nil, clk)

	host, err := s.CreateLobby(CreateLobbyRequest{PlayerName: "Vera", Seats: 3})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.StartLobby(host.GameID, host.Token)
	if err != nil {
		t.Fatal(err)
	}

	phase0, _ := phaseState(t, s, host.GameID)

	clk.advance(time.Hour)

	if res := s.Sweep(); res.Takeovers != 0 {
		t.Fatalf("single-human game taken over: %+v", res)
	}

	if phase, _ := phaseState(t, s, host.GameID); phase != phase0 {
		t.Fatalf("phase moved: %s -> %s", phase0, phase)
	}
}

// newLastPlayerService starts a two-human game with a 60 s last-player countdown only.
func newLastPlayerService(t *testing.T, store Store, clk *fakeClock) (*Service, LobbyResponse, LobbyResponse) {
	t.Helper()

	s, err := New(Options{Decider: SimpleDecider, Store: store, Now: clk.now, LastPlayerTimeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}

	host, err := s.CreateLobby(CreateLobbyRequest{PlayerName: "Vera", Seats: 3})
	if err != nil {
		t.Fatal(err)
	}

	friend, err := s.JoinLobby(host.Lobby.Code, JoinLobbyRequest{PlayerName: "Max"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.StartLobby(host.GameID, host.Token)
	if err != nil {
		t.Fatal(err)
	}

	return s, host, friend
}

// decideFor returns a legal decision for the player of a lobby response.
func decideFor(t *testing.T, s *Service, who LobbyResponse) engine.Decision {
	t.Helper()

	var dec engine.Decision

	err := s.WithGame(who.GameID, func(g *engine.Game) error {
		var err error

		dec, err = SimpleDecider(g, who.PlayerID, 0, mrand.New(mrand.NewPCG(1, 2)))

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return dec
}

// checkTurnLeft compares the countdown in the player's view; want < 0 means no countdown.
func checkTurnLeft(t *testing.T, s *Service, who LobbyResponse, want time.Duration) {
	t.Helper()

	v, err := s.View(who.GameID, who.Token)
	if err != nil {
		t.Fatal(err)
	}

	switch {
	case want < 0 && v.TurnLeftMs != nil:
		t.Fatalf("%s: unexpected countdown %d ms", v.Phase.ID, *v.TurnLeftMs)
	case want >= 0 && (v.TurnLeftMs == nil || *v.TurnLeftMs != want.Milliseconds()):
		t.Fatalf("%s: countdown %v, want %s", v.Phase.ID, v.TurnLeftMs, want)
	}
}

// TestLastPlayerTimeout: the countdown starts when one human is left, both players see it, and the
// bot decides only after the grace period. The next phase starts without a countdown.
func TestLastPlayerTimeout(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	s, host, friend := newLastPlayerService(t, nil, clk)

	clk.advance(time.Hour)
	checkTurnLeft(t, s, host, -1)

	if n := s.sweepTurns(); n != 0 {
		t.Fatalf("%d takeovers while two humans are deciding", n)
	}

	view, err := s.Submit(host.GameID, host.Token, decideFor(t, s, host))
	if err != nil {
		t.Fatal(err)
	}

	if view.TurnLeftMs == nil || *view.TurnLeftMs != time.Minute.Milliseconds() {
		t.Fatalf("countdown after the first decision: %v", view.TurnLeftMs)
	}

	clk.advance(20 * time.Second)
	checkTurnLeft(t, s, host, 40*time.Second)
	checkTurnLeft(t, s, friend, 40*time.Second)

	clk.advance(44 * time.Second)
	checkTurnLeft(t, s, friend, 0)

	if n := s.sweepTurns(); n != 0 {
		t.Fatalf("%d takeovers in the grace period", n)
	}

	clk.advance(time.Second)

	if n := s.sweepTurns(); n != 1 {
		t.Fatalf("%d takeovers after the grace period, want 1", n)
	}

	if phase, _ := phaseState(t, s, host.GameID); phase == view.Phase.ID {
		t.Fatalf("phase %s did not resolve", phase)
	}

	checkTurnLeft(t, s, host, -1)
}

// TestLastPlayerClockRollsBack: a decision that could not be saved starts no countdown.
func TestLastPlayerClockRollsBack(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	store := &failStore{}
	store.saved = map[string]Snapshot{}
	s, host, friend := newLastPlayerService(t, store, clk)

	store.fail = true

	_, err := s.Submit(host.GameID, host.Token, decideFor(t, s, host))
	if err == nil {
		t.Fatal("submit with a failing store succeeded")
	}

	checkTurnLeft(t, s, friend, -1)
}

// TestLastPlayerTimeoutOnlyMultiplayer: no countdown in solo games, in lobby games with one human
// or with the option off.
func TestLastPlayerTimeoutOnlyMultiplayer(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	s, host, _ := newLastPlayerService(t, nil, clk)

	solo := create(t, s, 3)
	if solo.View.TurnLeftMs != nil {
		t.Fatal("countdown in a solo game")
	}

	alone, err := s.CreateLobby(CreateLobbyRequest{PlayerName: "Vera", Seats: 2})
	if err != nil {
		t.Fatal(err)
	}

	view, err := s.StartLobby(alone.GameID, alone.Token)
	if err != nil || view.TurnLeftMs != nil {
		t.Fatalf("lobby game with one human: countdown %v, %v", view.TurnLeftMs, err)
	}

	clk.advance(time.Hour)

	if n := s.sweepTurns(); n != 0 {
		t.Fatalf("%d takeovers", n)
	}

	s.lastPlayerTimeout = 0

	view, err = s.Submit(host.GameID, host.Token, decideFor(t, s, host))
	if err != nil || view.TurnLeftMs != nil {
		t.Fatalf("option off: countdown %v, %v", view.TurnLeftMs, err)
	}

	clk.advance(time.Hour)

	if n := s.sweepTurns(); n != 0 {
		t.Fatalf("option off: %d takeovers", n)
	}
}

// TestLastPlayerClockAfterRestart: a loaded game that waits for one human restarts the countdown.
func TestLastPlayerClockAfterRestart(t *testing.T) {
	t.Parallel()

	clk := &fakeClock{t: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	s, host, friend := newLastPlayerService(t, nil, clk)

	_, err := s.Submit(host.GameID, host.Token, decideFor(t, s, host))
	if err != nil {
		t.Fatal(err)
	}

	clk.advance(30 * time.Second)

	snap, err := s.Export(host.GameID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.Import(snap)
	if err != nil {
		t.Fatal(err)
	}

	checkTurnLeft(t, s, friend, time.Minute)
}
