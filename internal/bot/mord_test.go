package bot

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"ruderspiel/internal/data"
	"ruderspiel/internal/engine"
)

// TestBotsPlayMord plays Mord auf der Wanderfahrt with bots only, for every player count.
func TestBotsPlayMord(t *testing.T) {
	t.Parallel()

	for players := data.MinMordPlayers; players <= data.MaxMordPlayers; players++ {
		for seed := range uint64(30) {
			playMordGame(t, players, seed)
		}
	}
}

func playMordGame(t *testing.T, players int, seed uint64) {
	t.Helper()

	cfg := engine.Config{Seed: seed, Mode: engine.ModeMord}
	for i := range players {
		cfg.Players = append(cfg.Players, engine.PlayerConfig{ID: fmt.Sprintf("p%d", i), IsBot: true})
	}

	game, err := engine.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	rng := rand.New(rand.NewPCG(seed, 3))

	for !game.Over() {
		pid := game.Pending()[0]

		dec, err := Decide(game, pid, PersonalityFor(int(seed%2)), rng)
		if err == nil {
			err = game.Submit(pid, dec)
		}

		if err != nil {
			t.Fatalf("%d players, seed %d, %s: %v", players, seed, pid, err)
		}
	}
}
