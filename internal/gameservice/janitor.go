package gameservice

import (
	"maps"
	"slices"
	"time"

	"ruderspiel/internal/engine"
)

// Background maintenance ("janitor") for the HTTP server:
//
//   - Turn timeout: in a started multiplayer game with more than one human seat that waits only
//     on humans, a player who has not decided within TurnTimeout of the phase starting gets a bot
//     decision (same Decider as the bot seats). The clock starts when a phase begins waiting on
//     humans; it lives in memory only, so a restart restarts it.
//   - Last player: once such a game waits for a single human, that player has LastPlayerTimeout
//     left. The UI shows the countdown and submits the player's draft at zero; if nothing arrives
//     within lastPlayerGrace, the bot decides.
//   - Stuck bots: a running game that waits on a bot (a bot failed during an earlier request) gets
//     its bots run again and is saved if they moved.
//   - Removal: lobbies that were never started are dropped after LobbyMaxAge, finished games after
//     FinishedMaxAge without activity and any game after IdleMaxAge without activity, together
//     with their join code, change counter and (if the store supports it) their snapshot.
//
// The WebAssembly build never starts the janitor.

// Deleter is an optional Store extension: Delete removes a persisted game. Called with the game
// lock held.
type Deleter interface {
	Delete(gameID string) error
}

// DefaultJanitorInterval is how often StartJanitor checks timeouts, stuck bots and old games.
const DefaultJanitorInterval = 30 * time.Second

const (
	// turnCheckInterval is how often StartJanitor checks the turn clocks only.
	turnCheckInterval = time.Second
	// lastPlayerGrace is the time after the countdown in which the player's browser can still
	// submit their draft before the bot decides.
	lastPlayerGrace = 5 * time.Second
)

// turnClock says what a game has been waiting for and since when.
type turnClock struct {
	phase string // the phase the game last waited in
	since time.Time

	last      string // the only human left to decide in phase, "" while there are more
	lastSince time.Time
}

// markWaiting restarts the turn clock when the game entered a new phase and the last player's
// clock when somebody became the only one left. Caller holds e.mu.
func (s *Service) markWaiting(e *gameEntry) {
	if e.game == nil {
		return
	}

	if id := e.game.PhaseID(); id != e.clock.phase {
		e.clock = turnClock{phase: id, since: s.now()}
	}

	last := lastHuman(e)
	if last != e.clock.last {
		e.clock.last, e.clock.lastSince = last, s.now()
	}
}

// lastHuman returns the only player a multiplayer game with at least two humans waits for, "" if it
// waits for nobody, for several players or for a bot. Caller holds e.mu.
func lastHuman(e *gameEntry) string {
	if e.lobby == nil || e.game.Over() || humanSeats(e.game.Config().Players) < 2 {
		return ""
	}

	pending := e.game.Pending()
	if len(pending) != 1 || pendingBotSeat(e.game) >= 0 {
		return ""
	}

	return pending[0]
}

// StartJanitor runs Sweep every interval (DefaultJanitorInterval if <= 0) and checks the turn clocks
// every second in a background goroutine until Close. Calling it twice is a no-op.
func (s *Service) StartJanitor(interval time.Duration) {
	if interval <= 0 {
		interval = DefaultJanitorInterval
	}

	s.janitorMu.Lock()
	defer s.janitorMu.Unlock()

	if s.stop != nil {
		return
	}

	s.stop = make(chan struct{})
	s.done = make(chan struct{})

	go func(stop <-chan struct{}, done chan<- struct{}) {
		defer close(done)

		t := time.NewTicker(interval)
		defer t.Stop()

		turns := time.NewTicker(turnCheckInterval)
		defer turns.Stop()

		for {
			select {
			case <-stop:
				return
			case <-turns.C:
				s.sweepTurns()
			case <-t.C:
				s.Sweep()
			}
		}
	}(s.stop, s.done)
}

// Close stops the janitor (if running) and waits for a running sweep to finish.
func (s *Service) Close() {
	s.janitorMu.Lock()
	defer s.janitorMu.Unlock()

	if s.stop == nil {
		return
	}

	close(s.stop)
	<-s.done
	s.stop, s.done = nil, nil
}

// SweepResult counts what one Sweep did.
type SweepResult struct {
	Takeovers      int // bot decisions made for timed-out humans
	LobbiesRemoved int // open lobbies dropped (stale or idle)
	GamesRemoved   int // started games dropped (finished or idle)
	BotsResumed    int // games whose stuck bots were run again
}

func (r *SweepResult) add(o SweepResult) {
	r.Takeovers += o.Takeovers
	r.LobbiesRemoved += o.LobbiesRemoved
	r.GamesRemoved += o.GamesRemoved
	r.BotsResumed += o.BotsResumed
}

// Sweep drops old lobbies and games, re-runs stuck bots and makes bot decisions for humans past
// the turn timeout.
func (s *Service) Sweep() SweepResult {
	var res SweepResult
	for _, e := range s.entries() {
		res.add(s.sweepEntry(e))
	}

	return res
}

// sweepTurns only makes the bot decisions that are due and returns their number.
func (s *Service) sweepTurns() int {
	taken := 0

	for _, e := range s.entries() {
		e.mu.Lock()
		if !e.removed {
			taken += s.takeOver(e)
		}
		e.mu.Unlock()
	}

	return taken
}

// entries returns all registered games and lobbies.
func (s *Service) entries() []*gameEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return slices.Collect(maps.Values(s.games))
}

func (s *Service) sweepEntry(e *gameEntry) SweepResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var res SweepResult

	switch {
	case e.removed:
	case e.game == nil: // open lobby
		if s.staleLobby(e) || s.idle(e) {
			if s.remove(e, "stale lobby") {
				res.LobbiesRemoved++
			}
		}
	case s.idle(e) || s.finishedExpired(e):
		reason := "idle game"
		if e.game.Over() {
			reason = "finished game"
		}

		if s.remove(e, reason) {
			res.GamesRemoved++
		}
	default:
		if s.resumeBots(e) {
			res.BotsResumed++
		}

		res.Takeovers = s.takeOver(e)
	}

	return res
}

// staleLobby reports an open lobby older than lobbyMaxAge. Caller holds e.mu.
func (s *Service) staleLobby(e *gameEntry) bool {
	return s.lobbyMaxAge > 0 && s.now().Sub(e.createdAt) >= s.lobbyMaxAge
}

// idle reports a game or lobby without activity for idleMaxAge. Caller holds e.mu.
func (s *Service) idle(e *gameEntry) bool {
	return s.idleMaxAge > 0 && s.now().Sub(e.lastActive) >= s.idleMaxAge
}

// finishedExpired reports a finished game without activity for finishedMaxAge. Caller holds e.mu.
func (s *Service) finishedExpired(e *gameEntry) bool {
	return s.finishedMaxAge > 0 && e.game != nil && e.game.Over() &&
		s.now().Sub(e.lastActive) >= s.finishedMaxAge
}

// remove drops the game from the store (if it supports Delete), the registry, the join codes and
// the notifier. On a store error the game stays and the next sweep retries. Caller holds e.mu;
// lock order is e.mu before s.mu.
func (s *Service) remove(e *gameEntry, reason string) bool {
	if d, ok := s.store.(Deleter); ok {
		err := d.Delete(e.id)
		if err != nil {
			s.log.Error("delete game failed", "game", e.id, "reason", reason, "err", err)
			return false
		}
	}

	e.removed = true

	s.mu.Lock()
	if s.games[e.id] == e {
		delete(s.games, e.id)
	}

	if e.lobby != nil && s.codes[e.lobby.Code] == e.id {
		delete(s.codes, e.lobby.Code)
	}
	s.mu.Unlock()

	s.events.forget(e.id)

	s.log.Info(reason+" removed", "game", e.id,
		"age", s.now().Sub(e.createdAt).Round(time.Second),
		"idle", s.now().Sub(e.lastActive).Round(time.Second))

	return true
}

// resumeBots runs the bots of a game that waits on a bot seat (a bot failed in an earlier
// request) and saves if they moved. Caller holds e.mu.
func (s *Service) resumeBots(e *gameEntry) bool {
	if pendingBotSeat(e.game) < 0 {
		return false
	}

	n, err := s.runBots(e)
	if err != nil {
		s.log.Error("janitor: bots failed again", "game", e.id, "err", err)
	}

	if n == 0 {
		return false
	}

	// save logs its own errors; there is nobody to report them to.
	_ = s.save(e)

	return true
}

// takeOver lets the bot decide for every human the current phase has waited on for longer than
// the turn timeout or whose countdown as the last player is over, then runs the bots and saves. Only
// multiplayer games with at least two human seats are affected: a single human keeps nobody
// waiting. Caller holds e.mu.
func (s *Service) takeOver(e *gameEntry) int {
	if !s.turnTimedOut(e) && !s.lastPlayerTimedOut(e) {
		return 0
	}

	g := e.game
	players := g.Config().Players

	phase := g.PhaseID()
	taken := 0

	for _, pid := range g.Pending() {
		if g.PhaseID() != phase || !slices.Contains(g.Pending(), pid) {
			break // the phase resolved with an earlier takeover
		}

		seat := slices.IndexFunc(players, func(p engine.PlayerConfig) bool { return p.ID == pid })
		if seat < 0 || players[seat].IsBot {
			continue
		}

		d, err := s.decide(g, pid, seat, e.botRNG(seat))
		if err == nil {
			err = g.Submit(pid, d)
		}

		if err != nil {
			s.log.Error("turn timeout: bot decision failed", "game", e.id, "player", pid, "phase", phase, "err", err)
			continue
		}

		taken++

		s.log.Info("turn timeout: bot decided for player", "game", e.id, "player", pid, "phase", phase,
			"waited", s.now().Sub(e.clock.since).Round(time.Second))
	}

	if taken == 0 {
		return 0
	}

	_, err := s.runBots(e)
	if err != nil {
		s.log.Error("turn timeout: bots failed", "game", e.id, "err", err)
	}

	// save logs its own errors; there is nobody to report them to.
	_ = s.save(e)

	return taken
}

// turnTimedOut reports a running multiplayer game with at least two humans that has waited in
// the same phase for longer than the turn timeout. Caller holds e.mu.
func (s *Service) turnTimedOut(e *gameEntry) bool {
	g := e.game

	return s.turnTimeout > 0 && g != nil && e.lobby != nil && !g.Over() &&
		g.PhaseID() == e.clock.phase && s.now().Sub(e.clock.since) >= s.turnTimeout &&
		humanSeats(g.Config().Players) >= 2
}

// lastPlayerTimedOut reports a game whose last player let the countdown and the grace period pass.
// Caller holds e.mu.
func (s *Service) lastPlayerTimedOut(e *gameEntry) bool {
	return s.lastPlayerTimeout > 0 && e.game != nil && e.clock.last != "" &&
		e.clock.last == lastHuman(e) && e.game.PhaseID() == e.clock.phase &&
		s.now().Sub(e.clock.lastSince) >= s.lastPlayerTimeout+lastPlayerGrace
}

// humanSeats counts the seats not played by a bot.
func humanSeats(players []engine.PlayerConfig) int {
	n := 0

	for _, p := range players {
		if !p.IsBot {
			n++
		}
	}

	return n
}
