package engine

import (
	"slices"

	"ruderspiel/internal/data"
)

// "Mord auf der Wanderfahrt" (ModeMord) is the Mörderspiel as a game of its own: no season, only
// the days and evenings of murder.go, with more days, places and murderers the more people play.
// The points are data.MordPoints; the most points win.

// startMord deals every player the rowers of the tour, draws the murderers and opens the first day.
func (g *Game) startMord() {
	setup := g.d.MordSetupFor(len(g.players))

	var pool []*rower

	for i := range g.d.Rowers {
		if r := &g.d.Rowers[i]; slices.Contains(g.d.Rules.Mord.Ages, r.Age) {
			pool = append(pool, newRowerFromData(r))
		}
	}

	shuffle(g.rng, pool)

	state := &murderState{
		rules: &data.Murder{Days: setup.Days, Places: setup.Places}, points: &g.d.Rules.Mord.Points,
		day: 1, votes: setup.Votes, lastVote: map[string]string{},
	}

	for i, pl := range g.players {
		pl.rowers = pool[i*setup.Rowers : (i+1)*setup.Rowers]
		sortRowers(pl.rowers)

		for _, r := range pl.rowers {
			state.people = append(state.people, &murderPerson{id: r.id, owner: pl.id})
		}
	}

	g.startMurder(state, setup.Murderers)
}

// finishMord scores the game and ends it; the solution stays visible in the game over phase.
func (g *Game) finishMord(state *murderState) {
	for _, pl := range g.players {
		sc := state.score(pl.id)
		pl.bonus = sc.Total
		state.scores = append(state.scores, sc)
	}

	g.gameOver()
	g.phase.murder = state
}

// score adds up the points of one player at the end of a Mord game.
func (m *murderState) score(playerID string) MurderScore {
	sc := MurderScore{PlayerID: playerID}
	own := m.murdererOf(playerID)

	for _, p := range m.living(playerID) {
		if p != own {
			sc.RowersLeft += m.points.RowerLeft
		}
	}

	if own == nil {
		sc.RightVotes = m.rightVotes(playerID) * m.points.RightVote
	} else {
		for _, p := range m.people {
			if p.killer == own {
				sc.Victims += m.points.Victim
			}
		}

		if own.out == "" {
			sc.Escaped = m.points.Escaped
		}
	}

	sc.Total = sc.RowersLeft + sc.RightVotes + sc.Victims + sc.Escaped

	return sc
}

// rightVotes counts the evenings on which the player accused a murderer.
func (m *murderState) rightVotes(playerID string) int {
	n := 0

	for _, day := range m.history {
		for _, v := range day.Votes {
			if v.PlayerID == playerID && m.isMurderer(m.person(v.AccusedID)) {
				n++
			}
		}
	}

	return n
}
