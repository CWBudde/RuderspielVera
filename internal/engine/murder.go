package engine

import (
	"slices"

	"ruderspiel/internal/data"
)

// Reasons why a rower is out of the Mörderspiel (MurderPerson.Out).
const (
	murderOutClip = "clip" // saw the clothes peg
	murderOutVote = "vote" // exposed by the vote
)

// murderPerson is one rower on the tour.
type murderPerson struct {
	id      string          // rower ID
	owner   string          // player ID
	out     string          // "" = still in
	outDay  int             // day the rower went out
	reward  int             // set at the end
	killers []*murderPerson // the murderers whose clothes peg this rower saw
}

// murderState is the running Mörderspiel. A murderer stays secret until exposed or done: only
// view(owner) may reveal it, never the log or a prompt. The season has one murderer; in a Mord
// game there can be more, each owned by a different player.
type murderState struct {
	rules        *data.Murder
	points       *data.MordPoints // Mord game: play for points instead of Motivation
	day          int              // 1-based
	votes        int              // votes that expose a rower
	people       []*murderPerson
	murderers    []*murderPerson
	history      []MurderDay
	lastVote     map[string]string      // player ID -> accused rower ID
	scores       []MurderScore          // Mord game: set at the end
	victims      int                    // Mord game: rowers a murderer may pick per day
	victimPoints int                    // Mord game: points per victim
	today        *MurderDay             // Mord game: the day whose clothes pegs are not shown yet
	clips        map[string]*MurderClip // Mord game: the open choice per player ID
	done         bool
}

func (m *murderState) person(rowerID string) *murderPerson {
	for _, p := range m.people {
		if p.id == rowerID {
			return p
		}
	}

	return nil
}

// living returns the rowers still in, of one player or of everybody (owner "").
func (m *murderState) living(owner string) []*murderPerson {
	var out []*murderPerson

	for _, p := range m.people {
		if p.out == "" && (owner == "" || p.owner == owner) {
			out = append(out, p)
		}
	}

	return out
}

func (m *murderState) isMurderer(p *murderPerson) bool { return slices.Contains(m.murderers, p) }

// murdererOf returns the murderer among the player's rowers (nil if there is none).
func (m *murderState) murdererOf(playerID string) *murderPerson {
	for _, p := range m.murderers {
		if p.owner == playerID {
			return p
		}
	}

	return nil
}

// atLarge returns the murderers still in.
func (m *murderState) atLarge() []*murderPerson {
	var out []*murderPerson

	for _, p := range m.murderers {
		if p.out == "" {
			out = append(out, p)
		}
	}

	return out
}

// decided reports whether the game cannot go on: every murderer is exposed or there are no more
// innocent rowers left than murderers.
func (m *murderState) decided() bool {
	free := len(m.atLarge())

	return free == 0 || len(m.living("")) <= 2*free
}

// votesNeeded is the number of votes that expose a rower: half of the players, rounded up.
func votesNeeded(players int) int { return (players + 1) / 2 }

// openMurder draws the murderer among all rowers picked in the selection phase and opens the
// first day. It reports false when nobody went on the tour.
func (g *Game) openMurder(sel *phase) bool {
	state := &murderState{
		rules: sel.selection.Murder, day: 1, votes: votesNeeded(len(g.players)), lastVote: map[string]string{},
	}

	for _, id := range sel.required {
		for _, rid := range sel.decisions[id].RowerIDs {
			state.people = append(state.people, &murderPerson{id: rid, owner: id})
		}
	}

	if len(state.people) == 0 {
		return false
	}

	g.startMurder(state, 1)

	return true
}

// startMurder draws the murderers, each from another player's rowers, and opens the first day.
func (g *Game) startMurder(state *murderState, murderers int) {
	free := slices.Clone(state.people)

	for range murderers {
		m := free[g.rng.IntN(len(free))]
		state.murderers = append(state.murderers, m)
		free = slices.DeleteFunc(free, func(p *murderPerson) bool { return p.owner == m.owner })
	}

	if state.decided() {
		g.finishMurder(state)
	} else {
		g.openMurderDay(state)
	}
}

// openMurderDay asks every player with rowers left where they spend the day.
func (g *Game) openMurderDay(m *murderState) {
	var required []string

	for _, id := range g.allPlayerIDs() {
		if len(m.living(id)) > 0 {
			required = append(required, id)
		}
	}

	p := g.newPhase(PhaseMurderDay, stageNone, required,
		msg("title.murderDay", "day", m.day, "days", m.rules.Days), msg("prompt.murderDay"))
	p.murder = m
}

// afterMurderPhase opens the vote after a day and the next day or the result after a vote.
func (g *Game) afterMurderPhase(p *phase) {
	m := p.murder

	switch {
	case m.decided() || (p.kind == PhaseMurderVote && m.day >= m.rules.Days):
		g.finishMurder(m)
	case p.kind == PhaseMurderDay && m.points != nil:
		g.openMurderClip(m)
	case p.kind == PhaseMurderDay || p.kind == PhaseMurderClip:
		vote := g.newPhase(PhaseMurderVote, stageNone, g.allPlayerIDs(),
			msg("title.murderVote", "day", m.day, "days", m.rules.Days),
			msg("prompt.murderVote", "votes", m.votes))
		vote.murder = m
	default:
		m.day++
		g.openMurderDay(m)
	}
}

// validatePlaces checks a day: every living own rower at one known place, and only the
// murderer's owner may show the clothes peg (in a Mord game that is a phase of its own).
func (m *murderState) validatePlaces(playerID string, dec Decision) error {
	living := m.living(playerID)
	seen := map[string]bool{}

	for _, a := range dec.Places {
		p := m.person(a.RowerID)
		if p == nil || p.owner != playerID || p.out != "" || seen[a.RowerID] {
			return invalid("err.murderPlaces")
		}

		if !slices.Contains(m.rules.Places, a.Place) {
			return invalid("err.murderPlace")
		}

		seen[a.RowerID] = true
	}

	if len(seen) != len(living) {
		return invalid("err.murderPlaces")
	}

	if own := m.murdererOf(playerID); dec.ShowClip && (m.points != nil || own == nil || own.out != "") {
		return invalid("err.murderClip")
	}

	return nil
}

// validateVote checks that the accused rower is on the tour and still in.
func (m *murderState) validateVote(dec Decision) error {
	if p := m.person(dec.AccusedID); p == nil || p.out != "" {
		return invalid("err.murderAccused")
	}

	return nil
}

// resolveMurder resolves a phase of the Mörderspiel.
func (g *Game) resolveMurder(p *phase) {
	switch p.kind {
	case PhaseMurderDay:
		g.resolveMurderDay(p)
	case PhaseMurderClip:
		g.resolveMurderClip(p)
	case PhaseMurderVote:
		g.resolveMurderVote(p)
	}
}

// resolveMurderDay reveals the places and, for every murderer who shows the clothes peg, puts one
// random innocent rower at the same place out of the game (game RNG).
func (g *Game) resolveMurderDay(p *phase) {
	state := p.murder
	at := map[string]string{}
	day := MurderDay{Day: state.day, VictimIDs: []string{}}

	for _, id := range p.required {
		for _, a := range p.decisions[id].Places {
			at[a.RowerID] = a.Place
		}
	}

	// Tour order, not the submitted order, so the list tells nothing about the players' input.
	for _, r := range state.living("") {
		day.Places = append(day.Places, MurderPlace{RowerID: r.id, Place: at[r.id]})
	}

	if state.points != nil {
		state.today = &day
		return
	}

	for _, murderer := range state.atLarge() {
		if !p.decisions[murderer.owner].ShowClip {
			continue
		}

		var near []*murderPerson

		for _, r := range state.living("") {
			if !state.isMurderer(r) && at[r.id] == at[murderer.id] {
				near = append(near, r)
			}
		}

		if len(near) > 0 {
			victim := near[g.rng.IntN(len(near))]
			victim.out, victim.outDay = murderOutClip, state.day
			day.VictimIDs = append(day.VictimIDs, victim.id)
		}
	}

	g.closeMurderDay(state, day)
}

// closeMurderDay publishes a day with its victims.
func (g *Game) closeMurderDay(state *murderState, day MurderDay) {
	// Tour order: any other order would tell which murderer struck where.
	slices.SortFunc(day.VictimIDs, func(a, b string) int {
		return slices.Index(state.people, state.person(a)) - slices.Index(state.people, state.person(b))
	})

	state.history = append(state.history, day)

	if len(day.VictimIDs) == 0 {
		g.addLog("info", "", msg("log.murderNoVictim", "day", state.day))
	}

	for _, id := range day.VictimIDs {
		g.addLog("info", "", msg("log.murderVictim", "day", state.day, "rower", g.murderName(state.person(id)),
			"place", Msg{Key: "murder.place." + placeOn(day, id)}))
	}
}

// resolveMurderVote counts the votes; everybody named by at least half of the players is out.
func (g *Game) resolveMurderVote(p *phase) {
	state := p.murder
	day := &state.history[len(state.history)-1]
	count := map[string]int{}

	for _, id := range p.required {
		accused := p.decisions[id].AccusedID
		count[accused]++
		state.lastVote[id] = accused
		day.Votes = append(day.Votes, MurderVote{PlayerID: id, AccusedID: accused})
	}

	for _, r := range state.people {
		if count[r.id] < state.votes {
			continue
		}

		r.out, r.outDay = murderOutVote, state.day
		day.Exposed = append(day.Exposed, r.id)

		if state.isMurderer(r) {
			g.addLog("info", "", msg("log.murderCaught", "day", state.day, "rower", g.murderName(r)))
		} else {
			g.addLog("info", "", msg("log.murderInnocent", "day", state.day, "rower", g.murderName(r)))
		}
	}
}

// reward is the Motivation of a rower at the end. Evenings that were not played any more count
// as survived for everybody still in.
func (m *murderState) reward(p *murderPerson) int {
	evenings := m.rules.Days
	if p.out != "" {
		evenings = p.outDay - 1
	}

	v := m.rules.Base + m.rules.PerEvening*evenings

	accused := m.person(m.lastVote[p.owner])

	bonus := accused != nil && m.isMurderer(accused) && m.murdererOf(p.owner) == nil
	if m.isMurderer(p) {
		bonus = p.out == ""
	}

	if bonus {
		v += m.rules.Bonus
	}

	return v
}

// finishMurder shows everybody the solution and grants the Motivation, or the points of a Mord game.
func (g *Game) finishMurder(state *murderState) {
	state.done = true

	for _, m := range state.atLarge() {
		g.addLog("info", "", msg("log.murderEscaped", "rower", g.murderName(m)))
	}

	if state.points != nil {
		g.finishMord(state)
		return
	}

	for _, pl := range g.players {
		var results []Msg

		for _, p := range state.people {
			if p.owner != pl.id {
				continue
			}

			r := pl.rower(p.id)
			p.reward = state.reward(p)
			r.addStat(StatMotivation, p.reward)
			results = append(results, msg("murder.reward", "rower", rowerName(r), "value", signed(p.reward)))
		}

		if len(results) > 0 {
			g.addLog("info", pl.id, msg("log.murderRewards", "player", pl.name, "results", list(results)))
		}
	}

	murderer := state.murderers[0]

	prompt := msg("prompt.murderEscaped", "rower", g.murderName(murderer))
	if murderer.out != "" {
		prompt = msg("prompt.murderCaught", "rower", g.murderName(murderer))
	}

	p := g.newPhase(PhaseAck, stageMurder, g.allPlayerIDs(), msg("title.murderResult"), prompt)
	p.murder = state
}

func (g *Game) murderName(p *murderPerson) any {
	return rowerName(g.playerByID(p.owner).rower(p.id))
}

// view is the game as playerID sees it: the owner of a murderer knows all murderers, the others only
// the exposed ones until the end.
func (m *murderState) view(playerID string) *MurderView {
	out := &MurderView{
		Day: m.day, Days: m.rules.Days, Places: slices.Clone(m.rules.Places), VotesNeeded: m.votes,
		MurdererIDs: []string{}, Murderers: len(m.murderers),
	}

	for _, p := range m.murderers {
		if m.done || p.out == murderOutVote || m.murdererOf(playerID) != nil {
			out.MurdererIDs = append(out.MurdererIDs, p.id)
		}
	}

	if m.done {
		out.Caught = len(m.atLarge()) == 0
		out.Scores = slices.Clone(m.scores)
	}

	for _, p := range m.people {
		out.People = append(out.People, MurderPerson{RowerID: p.id, PlayerID: p.owner, Out: p.out, Reward: p.reward})
	}

	out.Clip = m.clipFor(playerID)

	for _, d := range m.history {
		d.Places, d.Votes, d.Exposed = slices.Clone(d.Places), slices.Clone(d.Votes), slices.Clone(d.Exposed)
		d.VictimIDs = slices.Clone(d.VictimIDs)
		out.History = append(out.History, d)
	}

	return out
}
