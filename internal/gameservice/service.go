// Package gameservice is the transport-independent core of the Ruderspiel API: game registry,
// token check, bot loop, snapshots for persistence and the mapping of engine errors to
// {status, German message}. It is used by the HTTP server (internal/api) and by the WebAssembly
// build (cmd/wasm), so it must not import net/http or touch the file system.
package gameservice

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ruderspiel/internal/data"
	"ruderspiel/internal/engine"
)

// Decider makes the decision for a bot seat in the current phase. rng is the bot's own RNG
// (seeded from game seed and seat); it must not be shared with the game.
type Decider func(g *engine.Game, playerID string, seat int, rng *mrand.Rand) (engine.Decision, error)

// Suggester proposes a decision for a human's open phase (the "auto" buttons of the training and
// lineup screens). draft is what the player has set so far (may be empty or illegal); the proposal
// keeps it where the rules allow. It must not change the game or draw from the game's RNG.
type Suggester func(g *engine.Game, playerID string, draft engine.Decision) (engine.Decision, error)

// Status codes of service errors. They match HTTP so both transports report the same numbers.
const (
	StatusBadRequest   = 400
	StatusUnauthorized = 401
	StatusForbidden    = 403
	StatusNotFound     = 404
	StatusConflict     = 409
	StatusInternal     = 500
)

// Error is a failed service call: Status is HTTP-like, Msg is a message key (with params) that the
// UI translates. Transports send it as {"error": "<key>", "msg": {"key": …, "args": …}}.
type Error struct {
	Status int
	Msg    engine.Msg
}

// NewError builds an Error from a message key and name/value pairs (see engine.NewMsg).
func NewError(status int, key string, kv ...any) *Error {
	return &Error{Status: status, Msg: engine.NewMsg(key, kv...)}
}

func (e *Error) Error() string { return e.Msg.String() }

func newError(status int, key string, kv ...any) *Error { return NewError(status, key, kv...) }

// AsError maps any error to a *Error (unknown errors become a generic 500).
func AsError(err error) *Error {
	if se, ok := errors.AsType[*Error](err); ok {
		return se
	}

	return newError(StatusInternal, "err.internal")
}

// Store persists a game after every change. Save is called with the game lock held.
type Store interface {
	Save(snap Snapshot) error
}

// Options configures a Service.
type Options struct {
	Decider   Decider      // bot brain (required)
	Suggester Suggester    // optional: proposals for humans; without it Suggest reports 404
	Store     Store        // optional persistence
	Logger    *slog.Logger // defaults to slog.Default()
	Now       func() time.Time

	// TurnTimeout (> 0) lets the janitor decide for humans who keep a multiplayer game waiting
	// longer than this. 0 disables it.
	TurnTimeout time.Duration
	// LastPlayerTimeout (> 0) is the countdown of the last human a multiplayer game waits for,
	// shown in the UI (GameView.TurnLeftMs). The janitor decides for them lastPlayerGrace after it
	// has run out. 0 disables it.
	LastPlayerTimeout time.Duration
	// LobbyMaxAge (> 0) lets the janitor drop lobbies that were not started within this age.
	// 0 disables it.
	LobbyMaxAge time.Duration
	// FinishedMaxAge (> 0) lets the janitor drop finished games whose last activity is older
	// than this. 0 disables it.
	FinishedMaxAge time.Duration
	// IdleMaxAge (> 0) lets the janitor drop any game or lobby without activity for this long.
	// 0 disables it.
	IdleMaxAge time.Duration
}

// Service holds all games. The maps are guarded by mu; each game has its own mutex.
type Service struct {
	mu      sync.RWMutex
	games   map[string]*gameEntry
	codes   map[string]string // lobby join code -> game ID
	decide  Decider
	suggest Suggester
	store   Store
	log     *slog.Logger
	now     func() time.Time
	events  *notifier

	turnTimeout       time.Duration
	lastPlayerTimeout time.Duration
	lobbyMaxAge       time.Duration
	finishedMaxAge    time.Duration
	idleMaxAge        time.Duration

	janitorMu sync.Mutex
	stop      chan struct{} // closed by Close; nil while the janitor is not running
	done      chan struct{} // closed when the janitor goroutine has returned
}

// Bot display names per bot index (seat 1..5); one for every seat but the host's.
//
//nolint:gochecknoglobals // read-only name table
var botNames = []string{"Ruderclub Ihme", "Leine-Ruderer", "RV Maschsee", "RC Calenberg", "RG Steinhude"}

const (
	maxNameLen  = 24
	defaultName = "Du"
	defaultBots = 2
	maxBotSteps = 10000
)

// ErrNoDecider is returned by New when Options.Decider is nil.
var ErrNoDecider = errors.New("gameservice: Decider is required")

// New creates an empty service.
func New(opts Options) (*Service, error) {
	if opts.Decider == nil {
		return nil, ErrNoDecider
	}

	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}

	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}

	return &Service{
		games:   map[string]*gameEntry{},
		codes:   map[string]string{},
		decide:  opts.Decider,
		suggest: opts.Suggester,
		store:   opts.Store,
		log:     opts.Logger,
		now:     opts.Now,
		events:  newNotifier(),

		turnTimeout:       opts.TurnTimeout,
		lastPlayerTimeout: opts.LastPlayerTimeout,
		lobbyMaxAge:       opts.LobbyMaxAge,
		finishedMaxAge:    opts.FinishedMaxAge,
		idleMaxAge:        opts.IdleMaxAge,
	}, nil
}

// CreateRequest is the body of "create game".
type CreateRequest struct {
	PlayerName string  `json:"playerName"`
	Seed       *uint64 `json:"seed,omitempty"`
	Bots       *int    `json:"bots,omitempty"`
	// Guests lets real clubs start as guest crews (off by default).
	Guests bool `json:"guests,omitempty"`
}

// CreateResponse is the answer to "create game".
type CreateResponse struct {
	GameID   string          `json:"gameId"`
	PlayerID string          `json:"playerId"`
	Token    string          `json:"token"`
	View     engine.GameView `json:"view"`
}

// LogResponse is the full game log plus all competition results.
type LogResponse struct {
	Log     []engine.LogEntry          `json:"log"`
	Results []engine.CompetitionResult `json:"results"`
}

// gameEntry is one live game or open lobby. mu serialises all access to game, lobby, cfg and
// rngs; tokMu guards tokens, so authorize can check a token without taking the game lock.
type gameEntry struct {
	mu        sync.Mutex
	id        string
	game      *engine.Game  // nil while the lobby is open
	lobby     *Lobby        // nil for solo games
	cfg       engine.Config // lobby only: seed and the humans who joined so far
	createdAt time.Time
	// lastActive is the time of the last create, join, start or human decision (on load: the
	// snapshot's UpdatedAt). The janitor drops finished and idle games by it.
	lastActive time.Time
	rngs       map[int]*mrand.Rand // bot RNG per seat
	removed    bool                // dropped by the janitor; callers holding a stale pointer must not use it

	clock turnClock // for the turn timeouts (memory only)

	tokMu  sync.RWMutex
	tokens map[string]string // token -> player ID (only grows, while the lobby is open)
}

func newGameEntry(id string, g *engine.Game, tokens map[string]string, createdAt time.Time) *gameEntry {
	return &gameEntry{
		id: id, game: g, tokens: tokens, createdAt: createdAt, lastActive: createdAt,
		rngs: map[int]*mrand.Rand{},
	}
}

// playerFor returns the player ID behind token.
func (e *gameEntry) playerFor(token string) (string, bool) {
	e.tokMu.RLock()
	defer e.tokMu.RUnlock()

	pid, ok := e.tokens[token]

	return pid, ok
}

// started reports an error unless the game is running (a lobby has no game yet) and still
// registered. Caller holds e.mu.
func (e *gameEntry) started() error {
	if e.removed {
		return newError(StatusNotFound, "err.gameNotFound")
	}

	if e.game == nil {
		return newError(StatusConflict, "err.gameNotStarted")
	}

	return nil
}

// botRNG returns the bot's private RNG for a seat, seeded from (game seed, seat). After a reload
// the stream starts over; that is fine because past bot decisions are in the log.
func (e *gameEntry) botRNG(seat int) *mrand.Rand {
	if r, ok := e.rngs[seat]; ok {
		return r
	}

	stream := 0xB0700 + uint64(seat) //nolint:gosec // seat is a small non-negative index
	r := mrand.New(mrand.NewPCG(e.game.Config().Seed, stream))
	e.rngs[seat] = r

	return r
}

// Create starts a new game for one human (p1) and req.Bots bots, and runs the bots until the
// human is on turn.
func (s *Service) Create(req CreateRequest) (CreateResponse, error) {
	bots := defaultBots
	if req.Bots != nil {
		bots = *req.Bots
	}

	if bots < 1 || bots > data.MaxPlayers-1 {
		return CreateResponse{}, newError(StatusBadRequest, "err.botCount", "max", data.MaxPlayers-1)
	}

	seed := mrand.Uint64()
	if req.Seed != nil {
		seed = *req.Seed
	}

	id := randomHex(8)

	cfg := engine.Config{GameID: id, Seed: seed, Guests: req.Guests, Players: []engine.PlayerConfig{
		{ID: "p1", Name: CleanName(req.PlayerName)},
	}}
	for i := range bots {
		cfg.Players = append(cfg.Players, engine.PlayerConfig{
			ID: fmt.Sprintf("p%d", i+2), Name: botNames[i], IsBot: true,
		})
	}

	g, err := engine.New(cfg)
	if err != nil {
		s.log.Error("engine.New failed", "err", err)
		return CreateResponse{}, newError(StatusInternal, "err.createFailed")
	}

	token := randomHex(16)
	e := newGameEntry(id, g, map[string]string{token: "p1"}, s.now())

	e.mu.Lock()
	defer e.mu.Unlock()

	_, botErr := s.runBots(e)

	err = s.save(e)
	if err != nil {
		return CreateResponse{}, err
	}

	s.mu.Lock()
	s.games[id] = e
	s.mu.Unlock()

	if botErr != nil {
		return CreateResponse{}, botErr
	}

	s.log.Info("game created", "game", id, "seed", seed, "bots", bots, "guests", req.Guests)

	return CreateResponse{GameID: id, PlayerID: "p1", Token: token, View: s.view(e, "p1")}, nil
}

// View returns the game as seen by the token's player.
func (s *Service) View(gameID, token string) (engine.GameView, error) {
	e, pid, err := s.authorize(gameID, token)
	if err != nil {
		return engine.GameView{}, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	err = e.started()
	if err != nil {
		return engine.GameView{}, err
	}

	return s.view(e, pid), nil
}

// Submit records the human's decision, lets the bots catch up, persists and returns the new view.
func (s *Service) Submit(gameID, token string, dec engine.Decision) (engine.GameView, error) {
	e, pid, err := s.authorize(gameID, token)
	if err != nil {
		return engine.GameView{}, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	err = e.started()
	if err != nil {
		return engine.GameView{}, err
	}

	// Kept to roll back if the save fails, so memory never runs ahead of the store.
	before := e.game.Decisions()
	clock := e.clock

	err = e.game.Submit(pid, dec)
	if err != nil {
		var ve *engine.ValidationError
		switch {
		case errors.Is(err, engine.ErrStalePhase):
			return engine.GameView{}, newError(StatusConflict, "err.stalePhase")
		case errors.As(err, &ve):
			return engine.GameView{}, &Error{Status: StatusBadRequest, Msg: ve.Msg}
		default:
			s.log.Error("submit failed", "game", e.id, "player", pid, "err", err)
			return engine.GameView{}, newError(StatusInternal, "err.submitFailed")
		}
	}

	_, botErr := s.runBots(e)

	err = s.save(e)
	if err != nil {
		s.rollback(e, before)
		e.clock = clock

		return engine.GameView{}, err
	}

	e.lastActive = s.now()

	if botErr != nil {
		return engine.GameView{}, botErr
	}

	return s.view(e, pid), nil
}

// Suggest proposes a decision for the token's player in the open phase without submitting it.
// It completes draft, what the player has set so far; an empty draft.PhaseID skips the check for an
// outdated draft. Only training and regatta phases have suggestions.
func (s *Service) Suggest(gameID, token string, draft engine.Decision) (engine.Decision, error) {
	e, pid, err := s.authorize(gameID, token)
	if err != nil {
		return engine.Decision{}, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	err = e.started()
	if err != nil {
		return engine.Decision{}, err
	}

	switch {
	case e.game.Over():
		return engine.Decision{}, newError(StatusConflict, "err.gameOver")
	case draft.PhaseID != "" && draft.PhaseID != e.game.PhaseID():
		return engine.Decision{}, newError(StatusConflict, "err.stalePhase")
	case !slices.Contains(e.game.Pending(), pid):
		return engine.Decision{}, newError(StatusConflict, "err.notYourTurn")
	}

	kind := e.game.CurrentPhase(pid).Kind
	if s.suggest == nil || (kind != engine.PhaseTraining && kind != engine.PhaseRegatta) {
		return engine.Decision{}, newError(StatusNotFound, "err.noSuggestion")
	}

	d, err := s.suggest(e.game, pid, draft)
	if err != nil {
		s.log.Error("suggest failed", "game", e.id, "player", pid, "phase", e.game.PhaseID(), "err", err)
		return engine.Decision{}, newError(StatusInternal, "err.suggestFailed")
	}

	return d, nil
}

// Log returns the game log and all competition results (never nil slices).
func (s *Service) Log(gameID, token string) (LogResponse, error) {
	e, _, err := s.authorize(gameID, token)
	if err != nil {
		return LogResponse{}, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	err = e.started()
	if err != nil {
		return LogResponse{}, err
	}

	resp := LogResponse{Log: e.game.Log(), Results: e.game.Results()}
	if resp.Log == nil {
		resp.Log = []engine.LogEntry{}
	}

	if resp.Results == nil {
		resp.Results = []engine.CompetitionResult{}
	}

	return resp, nil
}

// Catalog returns the static card catalog.
func (s *Service) Catalog() (engine.CatalogView, error) {
	c, err := engine.Catalog()
	if err != nil {
		s.log.Error("catalog failed", "err", err)
		return engine.CatalogView{}, newError(StatusInternal, "err.catalogFailed")
	}

	return c, nil
}

// WithGame runs fn on the live game under its lock. Meant for tests and tools, not transports.
func (s *Service) WithGame(gameID string, fn func(*engine.Game) error) error {
	e := s.lookup(gameID)
	if e == nil {
		return newError(StatusNotFound, "err.gameNotFound")
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	err := e.started()
	if err != nil {
		return err
	}

	return fn(e.game)
}

// CheckToken reports (as *Error) whether the game exists and token belongs to one of its players.
func (s *Service) CheckToken(gameID, token string) error {
	_, _, err := s.authorize(gameID, token)
	return err
}

// view is the game as player pid sees it, with the last player's countdown. Caller holds e.mu.
func (s *Service) view(e *gameEntry, pid string) engine.GameView {
	v := e.game.View(pid)

	if s.lastPlayerTimeout > 0 && e.clock.last != "" {
		left := max(0, s.lastPlayerTimeout-s.now().Sub(e.clock.lastSince)).Milliseconds()
		v.TurnLeftMs = &left
	}

	return v
}

// rollback rebuilds the game from its config and an earlier decision log (after a failed save).
// Caller holds e.mu.
func (s *Service) rollback(e *gameEntry, decisions []engine.SubmittedDecision) {
	g, err := engine.Replay(e.game.Config(), decisions)
	if err != nil {
		// Cannot happen: the log was accepted move by move. Keep the newer game rather than none.
		s.log.Error("rollback replay failed", "game", e.id, "err", err)
		return
	}

	e.game = g
}

// runBots lets bots decide while the game is running and a pending player is a bot, so the view
// returned afterwards always waits on a human (or shows game over). It returns the number of bot
// decisions made. Caller holds e.mu.
func (s *Service) runBots(e *gameEntry) (int, error) {
	defer s.markWaiting(e)

	cfg := e.game.Config()
	for steps := 0; ; steps++ {
		seat := pendingBotSeat(e.game)
		if seat < 0 {
			return steps, nil
		}

		if steps >= maxBotSteps {
			s.log.Error("bots did not hand back control", "game", e.id, "steps", maxBotSteps)
			return steps, newError(StatusInternal, "err.botFailed")
		}

		pid := cfg.Players[seat].ID

		d, err := s.decide(e.game, pid, seat, e.botRNG(seat))
		if err == nil {
			err = e.game.Submit(pid, d)
		}

		if err != nil {
			s.log.Error("bot failed", "game", e.id, "player", pid, "phase", e.game.PhaseID(), "err", err)
			return steps, newError(StatusInternal, "err.botFailed")
		}
	}
}

// pendingBotSeat returns the seat of a bot the running game waits on, or -1 (also when the game
// is over or not started).
func pendingBotSeat(g *engine.Game) int {
	if g == nil || g.Over() {
		return -1
	}

	players := g.Config().Players
	for _, pid := range g.Pending() {
		i := slices.IndexFunc(players, func(p engine.PlayerConfig) bool { return p.ID == pid })
		if i >= 0 && players[i].IsBot {
			return i
		}
	}

	return -1
}

func (s *Service) lookup(gameID string) *gameEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.games[gameID]
}

// authorize resolves the game and the player behind token.
func (s *Service) authorize(gameID, token string) (*gameEntry, string, error) {
	e := s.lookup(gameID)
	if e == nil {
		return nil, "", newError(StatusNotFound, "err.gameNotFound")
	}

	token = strings.TrimSpace(token)
	if token == "" {
		return nil, "", newError(StatusUnauthorized, "err.noToken")
	}

	pid, ok := e.playerFor(token)
	if !ok {
		return nil, "", newError(StatusUnauthorized, "err.badToken")
	}

	return e, pid, nil
}

// CleanName normalises a player name: collapses whitespace, defaults to "Du", caps the length.
func CleanName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return defaultName
	}

	if utf8.RuneCountInString(name) > maxNameLen {
		name = strings.TrimSpace(string([]rune(name)[:maxNameLen]))
	}

	return name
}

// randomHex returns n random bytes as lowercase hex.
func randomHex(n int) string {
	b := make([]byte, n)

	_, err := rand.Read(b)
	if err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err)) // never fails on supported platforms
	}

	return hex.EncodeToString(b)
}

// ValidGameID reports whether id looks like a game ID (non-empty hex, at most 64 chars).
func ValidGameID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}

	_, err := hex.DecodeString(id)

	return err == nil
}
