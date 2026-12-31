package api

import (
	mrand "math/rand/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ruderspiel/internal/engine"
	"ruderspiel/internal/gameservice"
)

// TestSuggestionTakesDraft: the draft in the body reaches the suggester; {} means no draft, an
// outdated one is a 409.
func TestSuggestionTakesDraft(t *testing.T) {
	t.Parallel()

	echo := func(_ *engine.Game, _ string, draft engine.Decision) (engine.Decision, error) { return draft, nil }

	s, err := New(Options{Decider: SimpleDecider, Suggester: echo})
	if err != nil {
		t.Fatal(err)
	}

	hs := httptest.NewServer(s.Handler(nil))
	t.Cleanup(hs.Close)

	cl := &client{t: t, srv: hs}
	cr := cl.create(5)
	rng := mrand.New(mrand.NewPCG(5, 1))
	view := cr.View

	for view.Phase.Kind != engine.PhaseTraining {
		d := humanDecision(t, s, cr.GameID, cr.PlayerID, rng)
		if st := cl.do("POST", "/api/games/"+cr.GameID+"/decisions", cr.Token, d, &view); st != http.StatusOK {
			t.Fatalf("decision: %d", st)
		}
	}

	path := "/api/games/" + cr.GameID + "/suggestion"
	draft := engine.Decision{PhaseID: view.Phase.ID, Training: []engine.TrainingAlloc{{RowerID: "x", Points: 2}}}

	var got engine.Decision
	if st := cl.do("POST", path, cr.Token, draft, &got); st != http.StatusOK || len(got.Training) != 1 {
		t.Fatalf("suggestion with draft: %d %+v", st, got)
	}

	if st := cl.do("POST", path, cr.Token, struct{}{}, &got); st != http.StatusOK {
		t.Fatalf("suggestion without draft: %d", st)
	}

	var eb ErrorBody

	draft.PhaseID = "old"
	if st := cl.do("POST", path, cr.Token, draft, &eb); st != http.StatusConflict || eb.Error != "err.stalePhase" {
		t.Fatalf("outdated draft: %d %q", st, eb.Error)
	}
}

// TestLastPlayerCountdownInView: with the option on, the view after the first of two human
// decisions carries turnLeftMs.
func TestLastPlayerCountdownInView(t *testing.T) {
	t.Parallel()

	srv, err := New(Options{Decider: SimpleDecider, LastPlayerTimeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(srv.Close)

	hs := httptest.NewServer(srv.Handler(nil))
	t.Cleanup(hs.Close)

	cl := &client{t: t, srv: hs}

	var host, friend gameservice.LobbyResponse

	cl.do("POST", "/api/lobbies", "", gameservice.CreateLobbyRequest{PlayerName: "Vera", Seats: 2}, &host)
	cl.do("POST", "/api/lobbies/"+host.Lobby.Code+"/join", "", gameservice.JoinLobbyRequest{PlayerName: "Max"}, &friend)

	var view engine.GameView
	if st := cl.do("POST", "/api/games/"+host.GameID+"/start", host.Token, nil, &view); st != http.StatusOK {
		t.Fatalf("start: %d", st)
	}

	if view.TurnLeftMs != nil {
		t.Fatal("countdown while two humans are deciding")
	}

	d := humanDecision(t, srv, host.GameID, "p1", mrand.New(mrand.NewPCG(1, 1)))
	if st := cl.do("POST", "/api/games/"+host.GameID+"/decisions", host.Token, d, nil); st != http.StatusOK {
		t.Fatalf("decision: %d", st)
	}

	if st := cl.do("GET", "/api/games/"+host.GameID, friend.Token, nil, &view); st != http.StatusOK ||
		view.TurnLeftMs == nil || *view.TurnLeftMs <= 0 || *view.TurnLeftMs > time.Minute.Milliseconds() {
		t.Fatalf("view of the last player: %d, countdown %v", st, view.TurnLeftMs)
	}
}
