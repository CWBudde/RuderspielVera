package api

import (
	mrand "math/rand/v2"
	"net/http"
	"strings"
	"testing"

	"ruderspiel/internal/engine"
	"ruderspiel/internal/gameservice"
)

// TestLobbyFlow: host opens 3 seats, a friend joins with a lower-case code, the host starts, the
// third seat becomes a bot, and both humans play decisions until a phase resolves. The open
// lobby and the running game both survive a server restart.
func TestLobbyFlow(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	_, cl := newTestServer(t, dir)

	seed := uint64(7)

	var host gameservice.LobbyResponse
	if st := cl.do("POST", "/api/lobbies", "", gameservice.CreateLobbyRequest{
		PlayerName: "Vera", Seats: 3, Seed: &seed,
	}, &host); st != http.StatusCreated {
		t.Fatalf("create lobby: %d", st)
	}

	if !host.Lobby.Host || host.PlayerID != "p1" || len(host.Lobby.Code) != 6 {
		t.Fatalf("unexpected host response: %+v", host)
	}

	// Not started yet: the game view is a 409, the lobby view works.
	var eb ErrorBody
	if st := cl.do("GET", "/api/games/"+host.GameID, host.Token, nil, &eb); st != http.StatusConflict ||
		eb.Error != "err.gameNotStarted" {
		t.Fatalf("view before start: %d %q", st, eb.Error)
	}

	// Restart with the lobby open.
	_, cl = newTestServer(t, dir)

	var friend gameservice.LobbyResponse

	code := strings.ToLower(host.Lobby.Code[:3]) + "-" + host.Lobby.Code[3:]
	if st := cl.do("POST", "/api/lobbies/"+code+"/join", "", gameservice.JoinLobbyRequest{
		PlayerName: "Max",
	}, &friend); st != http.StatusCreated {
		t.Fatalf("join: %d", st)
	}

	if friend.PlayerID != "p2" || friend.Lobby.Host || len(friend.Lobby.Players) != 2 {
		t.Fatalf("unexpected join response: %+v", friend)
	}

	if st := cl.do("POST", "/api/games/"+host.GameID+"/start", friend.Token, nil, &eb); st != http.StatusForbidden {
		t.Fatalf("start by non-host: %d", st)
	}

	var view engine.GameView
	if st := cl.do("POST", "/api/games/"+host.GameID+"/start", host.Token, nil, &view); st != http.StatusOK {
		t.Fatalf("start: %d", st)
	}

	if len(view.Players) != 3 || !view.Players[2].IsBot || view.Players[1].Name != "Max" {
		t.Fatalf("unexpected players: %+v", view.Players)
	}

	if st := cl.do("POST", "/api/games/"+host.GameID+"/start", host.Token, nil, &eb); st != http.StatusConflict {
		t.Fatalf("second start: %d", st)
	}

	if st := cl.do("POST", "/api/lobbies/"+host.Lobby.Code+"/join", "", gameservice.JoinLobbyRequest{
		PlayerName: "Late",
	}, &eb); st != http.StatusConflict || eb.Error != "err.lobbyStarted" {
		t.Fatalf("join after start: %d %q", st, eb.Error)
	}

	// Restart with the game running, then the host decides first and waits for Max.
	s, cl := newTestServer(t, dir)
	firstPhase := view.Phase.ID

	submit := func(token, pid string) engine.GameView {
		t.Helper()

		var d engine.Decision

		err := s.Service().WithGame(host.GameID, func(g *engine.Game) error {
			var err error
			d, err = SimpleDecider(g, pid, 0, mrand.New(mrand.NewPCG(1, 2)))

			return err
		})
		if err != nil {
			t.Fatal(err)
		}

		var v engine.GameView
		if st := cl.do("POST", "/api/games/"+host.GameID+"/decisions", token, d, &v); st != http.StatusOK {
			t.Fatalf("decision by %s: %d", pid, st)
		}

		return v
	}

	if v := submit(host.Token, "p1"); !v.Phase.Waiting || v.Phase.ID != firstPhase {
		t.Fatalf("host should wait for Max: waiting=%v phase=%s", v.Phase.Waiting, v.Phase.ID)
	}

	if v := submit(friend.Token, "p2"); v.Phase.ID == firstPhase {
		t.Fatal("phase did not resolve after both humans decided")
	}

	var lv gameservice.LobbyView
	if st := cl.do("GET", "/api/games/"+host.GameID+"/lobby", friend.Token, nil, &lv); st != http.StatusOK ||
		!lv.Started || len(lv.Players) != 3 {
		t.Fatalf("lobby after start: %d %+v", st, lv)
	}
}

func TestLobbyErrors(t *testing.T) {
	t.Parallel()

	_, cl := newTestServer(t, "")

	var eb ErrorBody

	st := cl.do("POST", "/api/lobbies", "", gameservice.CreateLobbyRequest{Seats: 6}, &eb)
	if st != http.StatusBadRequest || eb.Error != "err.seatCount" {
		t.Fatalf("6 seats: %d %q", st, eb.Error)
	}

	st = cl.do("POST", "/api/lobbies/ZZZZZZ/join", "", gameservice.JoinLobbyRequest{}, &eb)
	if st != http.StatusNotFound {
		t.Fatalf("unknown code: %d", st)
	}

	var host gameservice.LobbyResponse
	cl.do("POST", "/api/lobbies", "", gameservice.CreateLobbyRequest{PlayerName: "A", Seats: 2}, &host)

	join := "/api/lobbies/" + host.Lobby.Code + "/join"
	if st := cl.do("POST", join, "", gameservice.JoinLobbyRequest{PlayerName: "B"}, nil); st != http.StatusCreated {
		t.Fatalf("join: %d", st)
	}

	st = cl.do("POST", join, "", gameservice.JoinLobbyRequest{PlayerName: "C"}, &eb)
	if st != http.StatusConflict || eb.Error != "err.lobbyFull" {
		t.Fatalf("full: %d %q", st, eb.Error)
	}
}

// TestFivePlayerLobby fills all five seats with humans and starts the game.
func TestFivePlayerLobby(t *testing.T) {
	t.Parallel()

	_, cl := newTestServer(t, "")

	var host gameservice.LobbyResponse

	st := cl.do("POST", "/api/lobbies", "", gameservice.CreateLobbyRequest{PlayerName: "A", Seats: 5}, &host)
	if st != http.StatusCreated {
		t.Fatalf("create: %d", st)
	}

	join := "/api/lobbies/" + host.Lobby.Code + "/join"

	for _, name := range []string{"B", "C", "D", "E"} {
		if st := cl.do("POST", join, "", gameservice.JoinLobbyRequest{PlayerName: name}, nil); st != http.StatusCreated {
			t.Fatalf("join %s: %d", name, st)
		}
	}

	var eb ErrorBody

	st = cl.do("POST", join, "", gameservice.JoinLobbyRequest{PlayerName: "F"}, &eb)
	if st != http.StatusConflict || eb.Error != "err.lobbyFull" {
		t.Fatalf("sixth player: %d %q", st, eb.Error)
	}

	var view engine.GameView

	st = cl.do("POST", "/api/games/"+host.GameID+"/start", host.Token, nil, &view)
	if st != http.StatusOK || len(view.Players) != 5 || view.Players[4].IsBot || view.Players[4].Name != "E" {
		t.Fatalf("start: %d, players %+v", st, view.Players)
	}
}

// TestFiveSeatLobbyFillsBots starts a five-seat lobby with only the host: four named bots join.
func TestFiveSeatLobbyFillsBots(t *testing.T) {
	t.Parallel()

	_, cl := newTestServer(t, "")

	var host gameservice.LobbyResponse
	cl.do("POST", "/api/lobbies", "", gameservice.CreateLobbyRequest{PlayerName: "A", Seats: 5}, &host)

	var view engine.GameView

	st := cl.do("POST", "/api/games/"+host.GameID+"/start", host.Token, nil, &view)
	if st != http.StatusOK || len(view.Players) != 5 {
		t.Fatalf("start: %d, players %+v", st, view.Players)
	}

	for _, p := range view.Players[1:] {
		if !p.IsBot || p.Name == "" {
			t.Errorf("seat %s: %+v, want a named bot", p.ID, p)
		}
	}
}

// TestMordLobby opens a six-seat Mord lobby, joins once and starts: four bots fill up.
func TestMordLobby(t *testing.T) {
	t.Parallel()

	_, cl := newTestServer(t, "")

	var eb ErrorBody

	for _, req := range []gameservice.CreateLobbyRequest{
		{Seats: 2, Mode: engine.ModeMord}, {Seats: 7, Mode: engine.ModeMord}, {Seats: 6}, {Seats: 3, Mode: "nope"},
	} {
		if st := cl.do("POST", "/api/lobbies", "", req, &eb); st != http.StatusBadRequest {
			t.Errorf("%+v: %d %q", req, st, eb.Error)
		}
	}

	var host, guest gameservice.LobbyResponse

	cl.do("POST", "/api/lobbies", "",
		gameservice.CreateLobbyRequest{PlayerName: "A", Seats: 6, Mode: engine.ModeMord}, &host)
	cl.do("POST", "/api/lobbies/"+host.Lobby.Code+"/join", "", gameservice.JoinLobbyRequest{PlayerName: "B"}, &guest)

	if guest.Lobby.Mode != engine.ModeMord {
		t.Fatalf("guest sees mode %q", guest.Lobby.Mode)
	}

	var view engine.GameView

	st := cl.do("POST", "/api/games/"+host.GameID+"/start", host.Token, nil, &view)
	if st != http.StatusOK || view.Mode != engine.ModeMord || len(view.Players) != 6 ||
		view.Phase.Kind != engine.PhaseMurderDay {
		t.Fatalf("start: %d, mode %q, %d players, %s", st, view.Mode, len(view.Players), view.Phase.Kind)
	}
}
