package gameservice

import (
	"errors"
	mrand "math/rand/v2"
	"testing"

	"ruderspiel/internal/engine"
)

// TestSuggest plays a game through the service and asks for a suggestion in every phase: training
// and regatta phases get the suggester's decision for the human, all other phases a 404. A
// failing suggester gives a 500 and a game over a 409.
var errSuggest = errors.New("suggest failed")

func TestSuggest(t *testing.T) {
	t.Parallel()

	calls := 0
	failNext := false
	suggester := func(g *engine.Game, pid string, _ engine.Decision) (engine.Decision, error) {
		calls++

		if failNext {
			failNext = false
			return engine.Decision{}, errSuggest
		}

		return SimpleDecider(g, pid, 0, mrand.New(mrand.NewPCG(1, 1)))
	}

	s, err := New(Options{Decider: SimpleDecider, Suggester: suggester})
	if err != nil {
		t.Fatal(err)
	}

	cr := create(t, s, 11)
	rng := mrand.New(mrand.NewPCG(11, 1))
	seen := map[engine.PhaseKind]bool{}

	view := cr.View
	for view.Phase.Kind != engine.PhaseGameOver {
		kind := view.Phase.Kind
		d, err := s.Suggest(cr.GameID, cr.Token, engine.Decision{})

		switch kind {
		case engine.PhaseTraining, engine.PhaseRegatta:
			if err != nil || d.PhaseID != view.Phase.ID {
				t.Fatalf("%s: suggestion %+v, %v", view.Phase.ID, d, err)
			}

			if !seen[kind] {
				failNext = true
				_, err = s.Suggest(cr.GameID, cr.Token, engine.Decision{})
				wantStatus(t, err, StatusInternal)
			}

			_, err = s.Suggest(cr.GameID, cr.Token, engine.Decision{PhaseID: "old"})
			wantStatus(t, err, StatusConflict)

			seen[kind] = true
		default:
			wantStatus(t, err, StatusNotFound)
		}

		view, err = s.Submit(cr.GameID, cr.Token, humanDecision(t, s, cr.GameID, rng))
		if err != nil {
			t.Fatal(err)
		}
	}

	if !seen[engine.PhaseTraining] || !seen[engine.PhaseRegatta] || calls == 0 {
		t.Fatalf("suggestions seen: %v, %d calls", seen, calls)
	}

	_, err = s.Suggest(cr.GameID, cr.Token, engine.Decision{})
	wantStatus(t, err, StatusConflict)

	_, err = s.Suggest(cr.GameID, "nope", engine.Decision{})
	wantStatus(t, err, StatusUnauthorized)
}

func TestSuggestWithoutSuggester(t *testing.T) {
	t.Parallel()

	s := newService(t, nil)
	cr := create(t, s, 3)
	rng := mrand.New(mrand.NewPCG(3, 1))

	for view := cr.View; view.Phase.Kind != engine.PhaseTraining; {
		var err error

		view, err = s.Submit(cr.GameID, cr.Token, humanDecision(t, s, cr.GameID, rng))
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err := s.Suggest(cr.GameID, cr.Token, engine.Decision{})
	wantStatus(t, err, StatusNotFound)
}
