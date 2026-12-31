package gameservice

import (
	"maps"
	"slices"
	"time"

	"ruderspiel/internal/engine"
)

// SnapshotVersion is bumped when the snapshot format changes incompatibly or when a rule change
// makes old decision logs replay differently (2: per-mille incidents, no Motivation training,
// Hildesheim loan boats, Motivation weight 1 everywhere; 3: season-aware Ereignisse, the larger
// event and Ereignis decks, trainer mood; 4: temporary Siegesmotivation instead of permanent Gold
// motivation, weaker guest crews, shorter regular regattas; 5: Krebs chance scaled by boat size
// and crew Technik, Seelenzwilling links a teammate, Wanderfahrt for Junioren only; 6: named city
// boats dealt at random with values 1/2/4, loan boats worth 0, own eights Kraftwerk / Paintrain,
// boat values count once instead of twice per seat; 7: Hannover content pack, eight more
// Ereignisse and six more event cards change the seeded deck draws; 8: premium boats Vierer mit
// Freunden and Blitz enlarge the draft pool; 9: trainer age bonuses change entry scores; 10: trainer
// id frau-linke renamed to frau-lincke; 11: all 18 boat classes at the five regular regattas, new
// Bundeswettbewerb station; 12: Aufholjagd, last place gets a stat boost with every event card;
// 13: Korbwurf, Basketball Motivation depends on hits and a result phase follows; 14: ergo
// fours at the Osnabrücker Ergo-Cup; 15: mutual Seelenzwilling cards no longer mirror training
// twice, a Sponsor extra pick is no longer lost when no draft opens, Materialschaden 3 % → 0.7 %;
// 16: per-stat crew aggregation (mean, median, …) with every stat weighted +1, Krebs by the
// weakest Technik, boat and trainer factor 2.5, retuned guest levels; 17: seasons per section
// (no Eisbaden / Nikolausrudern in summer) and own weather tables for Hildesheim and Bremen;
// 18: Ergo-Sprint at WR5, Motivation depends on clean strokes and a result phase follows;
// 19: one medal per crew member, so a 2x gold counts twice and bots plan for it; JTFO races
// award their own medals with guest crews, the team medal on top; lower guest offsets;
// 20: coxswains: Kinder fours and the eight need a cox (Entry.coxId), other fours may have one;
// a cox adds Technik + Motivation to the score and wins a medal;
// 21: guest crews are real clubs per race and only play when the game config asks for them,
// guest Ereignisse are not drawn without guests;
// 22: Kassel camp on exactly 6 rowers, who then play the volleyball mini game;
// 23: guest clubs reworked: RV Humboldtschule is no guest club, SRV Schillerschule is one;
// 24: the Wanderfahrt gives +4 Ausdauer only and is followed by the Mörderspiel for Motivation;
// 25: six more rower cards (Leonie, Alida, Leyla, Paul B, Manuel, Mala) change the deal and drafts;
// 26: Mord games ask for the clothes peg in a phase of its own; seasons are unchanged, see minVersion).
const SnapshotVersion = 26

// minVersion is the oldest version that still replays: a change to one game mode does not cost the
// saved games of the other. A lobby without decisions has nothing to replay.
func minVersion(snap Snapshot) int {
	if snap.Config.Mode == engine.ModeMord && len(snap.Decisions) > 0 {
		return 26
	}

	return 25
}

// Snapshot is everything needed to rebuild a game with engine.Replay: config (incl. seed),
// tokens and the decision log. It is the on-disk file of the HTTP server and the localStorage
// entry of the WebAssembly build.
type Snapshot struct {
	Version   int                        `json:"version"`
	Config    engine.Config              `json:"config"`
	Tokens    map[string]string          `json:"tokens"` // bearer token -> player ID
	Decisions []engine.SubmittedDecision `json:"decisions"`
	Lobby     *Lobby                     `json:"lobby,omitempty"` // multiplayer games only
	CreatedAt time.Time                  `json:"createdAt"`
	UpdatedAt time.Time                  `json:"updatedAt"`
}

// snapshot builds the snapshot of a live game. Caller holds e.mu.
func (s *Service) snapshot(e *gameEntry) Snapshot {
	e.tokMu.RLock()
	tokens := maps.Clone(e.tokens)
	e.tokMu.RUnlock()

	snap := Snapshot{
		Version:   SnapshotVersion,
		Tokens:    tokens,
		CreatedAt: e.createdAt,
		UpdatedAt: s.now(),
	}

	if e.lobby != nil {
		l := *e.lobby
		snap.Lobby = &l
	}

	if e.game == nil {
		snap.Config = e.cfg
		snap.Config.Players = slices.Clone(e.cfg.Players)
		snap.Decisions = []engine.SubmittedDecision{}
	} else {
		snap.Config = e.game.Config()
		snap.Decisions = e.game.Decisions()
	}

	return snap
}

// save hands the game to the store, if any. Caller holds e.mu.
func (s *Service) save(e *gameEntry) error {
	if s.store != nil {
		err := s.store.Save(s.snapshot(e))
		if err != nil {
			s.log.Error("save failed", "game", e.id, "err", err)
			return newError(StatusInternal, "err.saveFailed")
		}
	}

	// Every mutation ends in save, so this is the one place that tells subscribers.
	s.events.notify(e.id)

	return nil
}

// Export returns the snapshot of a game. Callers outside the service are responsible for
// keeping it private: it contains the bearer tokens.
func (s *Service) Export(gameID string) (Snapshot, error) {
	e := s.lookup(gameID)
	if e == nil {
		return Snapshot{}, newError(StatusNotFound, "err.gameNotFound")
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	return s.snapshot(e), nil
}

// Import replays a snapshot and registers the game, replacing a game with the same ID.
// A snapshot is normally saved after the bots handed control back, but not when a bot failed
// (the game was saved waiting on that bot). So Import runs the bots; it calls the store only if
// they made a move. A bot error is logged, not returned: the game is still registered and the
// janitor retries.
func (s *Service) Import(snap Snapshot) (string, error) {
	if snap.Version > 0 && snap.Version < minVersion(snap) {
		return "", newError(StatusBadRequest, "err.snapshotOld")
	}

	if snap.Version <= 0 || snap.Version > SnapshotVersion {
		return "", newError(StatusBadRequest, "err.snapshotVersion", "version", snap.Version)
	}

	id := snap.Config.GameID
	if !ValidGameID(id) {
		return "", newError(StatusBadRequest, "err.snapshotGameID")
	}

	tokens := snap.Tokens
	if tokens == nil {
		tokens = map[string]string{}
	}

	var e *gameEntry

	if snap.Lobby != nil && !snap.Lobby.Started {
		if !validLobby(snap.Lobby, snap.Config) {
			return "", newError(StatusBadRequest, "err.snapshotReplay")
		}

		e = newGameEntry(id, nil, tokens, snap.CreatedAt)
		e.cfg = snap.Config
	} else {
		g, err := engine.Replay(snap.Config, snap.Decisions)
		if err != nil {
			s.log.Error("replay failed", "game", id, "err", err)
			return "", newError(StatusBadRequest, "err.snapshotReplay")
		}

		e = newGameEntry(id, g, tokens, snap.CreatedAt)
	}

	if snap.Lobby != nil {
		l := *snap.Lobby
		e.lobby = &l
	}

	s.markWaiting(e) // the turn clocks restart on load

	// Activity clock: the last saved change, or now if the snapshot has no (sane) timestamp.
	e.lastActive = s.now()
	if !snap.UpdatedAt.IsZero() && snap.UpdatedAt.Before(e.lastActive) {
		e.lastActive = snap.UpdatedAt
	}

	s.catchUpBots(e)

	s.mu.Lock()
	s.games[id] = e

	if e.lobby != nil {
		s.codes[e.lobby.Code] = id
	}
	s.mu.Unlock()

	return id, nil
}

// catchUpBots runs the bots of a freshly imported game that waits on a bot and saves if they
// moved. e is not registered yet, but runBots and save expect the lock, so it is taken here.
func (s *Service) catchUpBots(e *gameEntry) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if pendingBotSeat(e.game) < 0 {
		return
	}

	n, err := s.runBots(e)
	if err != nil {
		s.log.Error("import: bots failed", "game", e.id, "err", err)
	}

	if n > 0 {
		_ = s.save(e) // logs its own error; the next change saves again
	}
}

// Count returns the number of registered games.
func (s *Service) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.games)
}
