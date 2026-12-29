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
		day: 1, votes: setup.Votes, victims: setup.Victims, victimPoints: setup.VictimPoints, lastVote: map[string]string{},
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

// openMurderClip opens the choice who sees the clothes peg. Every player with rowers left takes part, so
// that nobody can tell the murderers by who is still busy.
func (g *Game) openMurderClip(state *murderState) {
	state.clips = map[string]*MurderClip{}

	var required []string

	for _, pid := range g.allPlayerIDs() {
		living := state.living(pid)
		if len(living) == 0 {
			continue
		}

		required = append(required, pid)

		self := state.murdererOf(pid)
		if self == nil || self.out != "" {
			self = g.clipDecoy(state, living)
		}

		state.clips[pid] = &MurderClip{
			RowerID: self.id, Place: placeOn(*state.today, self.id), Candidates: state.near(self), Max: state.victims,
		}
	}

	p := g.newPhase(PhaseMurderClip, stageNone, required,
		msg("title.murderClip", "day", state.day, "days", state.rules.Days), msg("prompt.murderClip"))
	p.murder = state
}

// clipDecoy draws the rower an innocent player looks around with, one who is not alone if possible.
func (g *Game) clipDecoy(state *murderState, living []*murderPerson) *murderPerson {
	company := slices.DeleteFunc(slices.Clone(living), func(p *murderPerson) bool { return len(state.near(p)) == 0 })
	if len(company) == 0 {
		company = living
	}

	return company[g.rng.IntN(len(company))]
}

// near returns the rowers at the same place as self today; a murderer does not see accomplices.
func (m *murderState) near(self *murderPerson) []string {
	out := []string{}
	place := placeOn(*m.today, self.id)

	for _, p := range m.living("") {
		if p != self && placeOn(*m.today, p.id) == place && (!m.isMurderer(self) || !m.isMurderer(p)) {
			out = append(out, p.id)
		}
	}

	return out
}

// validateClip checks that the picked rowers are on offer and not too many.
func (m *murderState) validateClip(playerID string, dec Decision) error {
	clip := m.clips[playerID]
	if len(dec.ClipIDs) > clip.Max {
		return invalid("err.murderClipCount", "max", clip.Max)
	}

	for i, id := range dec.ClipIDs {
		if !slices.Contains(clip.Candidates, id) || slices.Contains(dec.ClipIDs[:i], id) {
			return invalid("err.murderClipRower")
		}
	}

	return nil
}

// resolveMurderClip puts everybody out who saw a clothes peg. Two murderers may pick the same rower;
// then both get the points.
func (g *Game) resolveMurderClip(p *phase) {
	state := p.murder
	day := *state.today

	for _, murderer := range state.atLarge() {
		for _, id := range p.decisions[murderer.owner].ClipIDs {
			victim := state.person(id)
			victim.killers = append(victim.killers, murderer)

			if victim.out == "" {
				victim.out, victim.outDay = murderOutClip, state.day
				day.VictimIDs = append(day.VictimIDs, id)
			}
		}
	}

	state.today, state.clips = nil, nil
	g.closeMurderDay(state, day)
}

// clipFor returns a copy of the player's open clothes peg choice (nil if there is none).
func (m *murderState) clipFor(playerID string) *MurderClip {
	clip := m.clips[playerID]
	if clip == nil {
		return nil
	}

	cp := *clip
	cp.Candidates = slices.Clone(clip.Candidates)

	return &cp
}

// placeOn returns where a rower spent the day.
func placeOn(day MurderDay, rowerID string) string {
	for _, p := range day.Places {
		if p.RowerID == rowerID {
			return p.Place
		}
	}

	return ""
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

	if own == nil {
		sc.RowersLeft = len(m.living(playerID)) * m.points.RowerLeft
		sc.RightVotes = m.rightVotes(playerID) * m.points.RightVote
	} else {
		for _, p := range m.people {
			if slices.Contains(p.killers, own) {
				sc.Victims += m.victimPoints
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
