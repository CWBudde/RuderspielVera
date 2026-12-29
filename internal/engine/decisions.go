package engine

import (
	"errors"
	"fmt"
	"slices"

	"ruderspiel/internal/data"
)

// ErrStalePhase is returned when a decision names a phase that is no longer open (HTTP 409).
// The UI shows the message key "err.stalePhase".
var ErrStalePhase = errors.New("err.stalePhase")

// ValidationError is an invalid decision (HTTP 400); Msg is shown in the UI.
type ValidationError struct{ Msg Msg }

func (e *ValidationError) Error() string { return e.Msg.String() }

// invalid builds a ValidationError from a message key and name/value pairs (see NewMsg).
func invalid(key string, kv ...any) error {
	return &ValidationError{Msg: msg(key, kv...)}
}

// SubmittedDecision is one entry of the persisted decision log.
type SubmittedDecision struct {
	PlayerID string   `json:"playerId"`
	Decision Decision `json:"decision"`
}

// Submit validates and records a decision. When the last required decision of the phase arrives,
// the phase is resolved and the game advances to the next phase.
func (g *Game) Submit(playerID string, dec Decision) error {
	if g.over {
		return invalid("err.gameOver")
	}

	pl := g.playerByID(playerID)
	if pl == nil {
		return invalid("err.unknownPlayer")
	}

	p := g.phase
	if dec.PhaseID != p.id {
		return ErrStalePhase
	}

	if !p.isRequired(playerID) {
		return invalid("err.notYourTurn")
	}

	if _, done := p.decisions[playerID]; done {
		return invalid("err.alreadyDecided")
	}

	if dec.Kind != p.kind {
		return invalid("err.wrongKind", "want", string(p.kind), "got", string(dec.Kind))
	}

	err := g.validate(pl, p, dec)
	if err != nil {
		return err
	}

	dec = cloneDecision(dec)
	p.decisions[playerID] = dec

	g.decisions = append(g.decisions, SubmittedDecision{PlayerID: playerID, Decision: dec})
	if len(p.decisions) == len(p.required) {
		g.resolve(p)
		g.afterPhase(p)
	}

	return nil
}

func (g *Game) validate(pl *player, p *phase, dec Decision) error {
	switch p.kind {
	case PhaseAck:
		return nil
	case PhaseTraining:
		return g.validateTraining(pl, p, dec.Training)
	case PhaseSelection:
		mg, kind := p.selection.MiniGame()
		if kind == data.MiniGameVolleyball {
			return validateVolleyball(mg, p.team[pl.id], dec)
		}

		err := validateSelection(pl, p, dec.RowerIDs)
		if err != nil {
			return err
		}

		if dec.Rallies != nil {
			return invalid("err.ralliesNotAllowed")
		}

		return validateThrows(mg, dec.RowerIDs, dec.Throws)
	case PhaseEventSwap:
		return validateSwap(dec.Swap)
	case PhaseRegatta:
		return g.validateEntries(pl, p.comp, dec.TrainerID, dec.Entries)
	case PhaseMurderDay:
		return p.murder.validatePlaces(pl.id, dec)
	case PhaseMurderClip:
		return p.murder.validateClip(pl.id, dec)
	case PhaseMurderVote:
		return p.murder.validateVote(dec)
	case PhaseDraft:
		if !g.draft.valid(dec.DraftCardID) {
			return invalid("err.cardNotOffered")
		}

		return nil
	}

	return invalid("err.noDecision")
}

// resolve applies all decisions of a phase in seat order (deterministic RNG order).
func (g *Game) resolve(p *phase) {
	switch p.kind {
	case PhaseTraining:
		for _, id := range p.required {
			g.applyTraining(g.playerByID(id), p.decisions[id].Training)
		}
	case PhaseSelection:
		for _, id := range p.required {
			mg, kind := p.selection.MiniGame()

			switch {
			case kind == data.MiniGameVolleyball:
				p.miniGameResults[id] = g.applyVolleyball(g.playerByID(id), mg, p.decisions[id])
			case mg != nil:
				p.miniGameResults[id] = g.applyMiniGame(g.playerByID(id), mg, kind, p.decisions[id])
			default:
				g.applySelection(g.playerByID(id), p, p.decisions[id].RowerIDs)
			}
		}
	case PhaseEventSwap:
		for _, id := range p.required {
			g.applySwap(g.playerByID(id), p.swap[id], p.decisions[id].Swap)
		}
	case PhaseMurderDay, PhaseMurderClip, PhaseMurderVote:
		g.resolveMurder(p)
	case PhaseRegatta:
		g.resolveCompetition(p)
	case PhaseDraft:
		for _, id := range p.required {
			g.applyDraftPick(g.playerByID(id), p.decisions[id].DraftCardID)
		}
	}
}

// cloneDecision deep-copies the payload fields that belong to d.Kind and drops all others, so
// the decision log stores only what the phase reads (e.g. an ack carries no training or entries).
func cloneDecision(dec Decision) Decision {
	cp := Decision{PhaseID: dec.PhaseID, Kind: dec.Kind}

	switch dec.Kind {
	case PhaseTraining:
		cp.Training = slices.Clone(dec.Training)
	case PhaseSelection:
		cp.RowerIDs = slices.Clone(dec.RowerIDs)
		cp.Throws = slices.Clone(dec.Throws)

		if dec.Rallies != nil {
			r := *dec.Rallies
			cp.Rallies = &r
		}
	case PhaseEventSwap:
		if dec.Swap != nil {
			s := *dec.Swap
			cp.Swap = &s
		}
	case PhaseRegatta:
		cp.TrainerID = dec.TrainerID

		if len(dec.Entries) > 0 {
			cp.Entries = make([]Entry, len(dec.Entries))
			for i, e := range dec.Entries {
				cp.Entries[i] = Entry{
					RaceID: e.RaceID, RowerIDs: slices.Clone(e.RowerIDs), BoatID: e.BoatID, CoxID: e.CoxID,
				}
			}
		}
	case PhaseMurderDay:
		cp.Places = slices.Clone(dec.Places)
		cp.ShowClip = dec.ShowClip
	case PhaseMurderClip:
		cp.ClipIDs = slices.Clone(dec.ClipIDs)
	case PhaseMurderVote:
		cp.AccusedID = dec.AccusedID
	case PhaseDraft:
		cp.DraftCardID = dec.DraftCardID
	case PhaseAck, PhaseGameOver:
	}

	return cp
}

// Replay rebuilds a game from its config and decision log. Any rejected decision is an error.
func Replay(cfg Config, log []SubmittedDecision) (*Game, error) {
	g, err := New(cfg)
	if err != nil {
		return nil, err
	}

	for i, sd := range log {
		err := g.Submit(sd.PlayerID, sd.Decision)
		if err != nil {
			return nil, fmt.Errorf("replay decision %d (%s, %s): %w", i, sd.PlayerID, sd.Decision.PhaseID, err)
		}
	}

	return g, nil
}

// Decisions returns a copy of the accepted decision log (for persistence).
func (g *Game) Decisions() []SubmittedDecision { return slices.Clone(g.decisions) }

// Config returns the configuration the game was created with.
func (g *Game) Config() Config { return g.cfg }

// Over reports whether the season has ended.
func (g *Game) Over() bool { return g.over }

// Winners returns the winning player IDs (several on a tie); empty before game over.
func (g *Game) Winners() []string { return slices.Clone(g.winners) }

// Log returns the full resolution log.
func (g *Game) Log() []LogEntry { return append([]LogEntry{}, g.log...) }

// Results returns all competition results so far.
func (g *Game) Results() []CompetitionResult {
	out := make([]CompetitionResult, len(g.results))
	for i, r := range g.results {
		out[i] = cloneResult(r)
		fillNil(&out[i])
	}

	return out
}

// PhaseID returns the ID of the currently open phase.
func (g *Game) PhaseID() string { return g.phase.id }

// Pending returns the IDs of players whose decision the current phase still needs.
func (g *Game) Pending() []string {
	var ids []string

	for _, id := range g.phase.required {
		if _, ok := g.phase.decisions[id]; !ok {
			ids = append(ids, id)
		}
	}

	return ids
}
