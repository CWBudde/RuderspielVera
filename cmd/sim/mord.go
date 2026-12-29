package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"

	"ruderspiel/internal/bot"
	"ruderspiel/internal/data"
	"ruderspiel/internal/engine"
)

var errMordUnfinished = errors.New("mord: no game over")

// reportMord plays games of "Mord auf der Wanderfahrt" for every player count and prints how often
// the murderers are caught and whether owning one is an advantage.
func reportMord(games int, seed uint64) error {
	fmt.Println("players  all caught  exposed   days  still in  points murderer/others  wins murderer/fair")

	for players := data.MinMordPlayers; players <= data.MaxMordPlayers; players++ {
		var caught, exposed, days, left, owner, others, wins, fair agg

		views, err := playMords(games, seed, players)
		if err != nil {
			return err
		}

		for _, view := range views {
			murder := view.Phase.Murder
			caught.add(boolTo(murder.Caught))
			days.add(float64(murder.Day))

			in := 0

			for _, p := range murder.People {
				if p.Out == "" {
					in++
				}

				if slices.Contains(murder.MurdererIDs, p.RowerID) {
					exposed.add(boolTo(p.Out != ""))
				}
			}

			left.add(float64(in))

			won := 0.0

			for _, sc := range murder.Scores {
				if !ownsMurderer(murder, sc.PlayerID) {
					others.add(float64(sc.Total))
					continue
				}

				owner.add(float64(sc.Total))

				if slices.Contains(view.Winners, sc.PlayerID) {
					won += 1 / float64(len(view.Winners))
				}
			}

			wins.add(won)
			fair.add(float64(murder.Murderers) / float64(players))
		}

		fmt.Printf("%7d  %9.0f%%  %6.0f%%  %5.1f  %8.1f  %15.1f / %4.1f  %12.0f%% / %.0f%%\n", players, 100*caught.mean(),
			100*exposed.mean(), days.mean(), left.mean(), owner.mean(), others.mean(), 100*wins.mean(), 100*fair.mean())
	}

	return nil
}

// playMords plays the games in parallel and returns the final views in seed order.
func playMords(games int, seed uint64, n int) ([]engine.GameView, error) {
	views, errs := make([]engine.GameView, games), make([]error, games)
	jobs := make(chan int)

	var wg sync.WaitGroup

	for range runtime.NumCPU() {
		wg.Go(func() {
			for i := range jobs {
				views[i], errs[i] = playMord(seed+uint64(i), n) //nolint:gosec // i >= 0
			}
		})
	}

	for i := range games {
		jobs <- i
	}

	close(jobs)
	wg.Wait()

	return views, errors.Join(errs...)
}

func ownsMurderer(m *engine.MurderView, playerID string) bool {
	return slices.ContainsFunc(m.People, func(p engine.MurderPerson) bool {
		return p.PlayerID == playerID && slices.Contains(m.MurdererIDs, p.RowerID)
	})
}

func boolTo(b bool) float64 {
	if b {
		return 1
	}

	return 0
}

func playMord(seed uint64, n int) (engine.GameView, error) {
	cfg := engine.Config{Seed: seed, Mode: engine.ModeMord}
	rngs := make([]*rand.Rand, n)

	for s := range n {
		cfg.Players = append(cfg.Players, engine.PlayerConfig{ID: fmt.Sprintf("p%d", s), IsBot: true})
		rngs[s] = rand.New(rand.NewPCG(seed, 1000+uint64(s)))
	}

	g, err := engine.New(cfg)
	if err != nil {
		return engine.GameView{}, fmt.Errorf("mord: %w", err)
	}

	for steps := 0; !g.Over(); steps++ {
		if steps > 1000 {
			return engine.GameView{}, errMordUnfinished
		}

		for _, pid := range g.Pending() {
			s := seatOf(pid)

			dec, err := bot.Decide(g, pid, bot.PersonalityFor(s), rngs[s])
			if err == nil {
				err = g.Submit(pid, dec)
			}

			if err != nil {
				return engine.GameView{}, fmt.Errorf("mord seed %d, %s: %w", seed, pid, err)
			}
		}
	}

	return g.View("p0"), nil
}

// listMord prints a few single games per player count.
func listMord(games int, seed uint64) error {
	for players := data.MinMordPlayers; players <= data.MaxMordPlayers; players++ {
		views, err := playMords(games, seed, players)
		if err != nil {
			return err
		}

		for i, view := range views {
			murder := view.Phase.Murder
			fmt.Printf("%d players, game %d: %d days, all caught %t, winners", players, i+1, murder.Day, murder.Caught)

			for _, sc := range murder.Scores {
				if !slices.Contains(view.Winners, sc.PlayerID) {
					continue
				}

				role := "innocent"
				if ownsMurderer(murder, sc.PlayerID) {
					role = "murderer"
				}

				fmt.Printf(" %s (%s, %d)", sc.PlayerID, role, sc.Total)
			}

			fmt.Println()
		}
	}

	return nil
}
