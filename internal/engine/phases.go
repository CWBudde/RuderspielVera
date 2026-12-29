package engine

import (
	"fmt"
	"slices"

	"ruderspiel/internal/data"
)

// stage distinguishes ack phases (and other phases) that need different follow-ups.
type stage int

const (
	stageNone stage = iota
	stageSetup
	stageEventReveal
	stageEreignisReveal
	stageResult
	stageMiniGame
	stageMurder
)

// phase is one decision round. It is resolved when every required player has decided.
type phase struct {
	id        string
	kind      PhaseKind
	stage     stage
	title     Msg
	prompt    Msg
	required  []string // player IDs in seat order
	decisions map[string]Decision

	points      int             // training / camp
	minRowers   int             // camp
	maxRowers   int             // camp
	camp        *data.Camp      // camp: the volleyball game follows when it has one
	count       int             // selection
	selection   *data.Selection // selection effect
	selectionID string
	// team is the fixed volleyball team per player (the rowers trained at the camp, in order).
	team map[string][]string
	// miniGameResults is the result prompt per player, filled when a mini game selection resolves.
	miniGameResults map[string]Msg
	comp            *compState   // regatta
	murder          *murderState // Mörderspiel, handed on from phase to phase
	swap            map[string]string
	prompts         map[string]Msg      // per-player prompt override
	newEvents       map[string][]string // event reveal: rower IDs that got a card, per player
	ereignis        *EreignisView
}

func (p *phase) isRequired(playerID string) bool {
	return slices.Contains(p.required, playerID)
}

func (g *Game) allPlayerIDs() []string {
	ids := make([]string, len(g.players))
	for i, p := range g.players {
		ids[i] = p.id
	}

	return ids
}

func (g *Game) newPhase(kind PhaseKind, st stage, required []string, title, prompt Msg) *phase {
	p := &phase{
		id:        fmt.Sprintf("%d-%s-%d", g.station, kind, g.phaseSeq),
		kind:      kind,
		stage:     st,
		title:     title,
		prompt:    prompt,
		required:  required,
		decisions: map[string]Decision{},
	}
	g.phaseSeq++
	g.phase = p

	return p
}

// enterStation moves the calendar figure and opens the station's first phase.
func (g *Game) enterStation(i int) {
	g.station = i

	st := g.currentStation()
	if i > 0 {
		g.addLog("station", "", dataMsg("station", st.ID, "name"))

		if st.Section != g.d.Calendar[i-1].Section {
			g.driftMood()
		}
	}

	all := g.allPlayerIDs()

	switch StationType(st.Type) {
	case StationSetup:
		g.newPhase(PhaseAck, stageSetup, all, dataMsg("station", st.ID, "name"), msg("prompt.setup"))
	case StationTraining:
		pts := g.consumeTrainingPoints()
		p := g.newPhase(PhaseTraining, stageNone, all, dataMsg("station", st.ID, "name"),
			msg("prompt.training", "points", pts))
		p.points = pts
	case StationCamp:
		c := g.d.CampOf(*st)
		prompt := msg("prompt.camp", "points", c.Points, "maxRowers", c.MaxRowers)

		if c.Volleyball != nil {
			prompt = msg("prompt.campVolleyball", "points", c.Points, "count", c.MinRowers,
				"rallies", c.Volleyball.Tries())
		}

		p := g.newPhase(PhaseTraining, stageNone, all, dataMsg("station", st.ID, "name"), prompt)
		p.points, p.minRowers, p.maxRowers, p.camp = c.Points, c.MinRowers, c.MaxRowers, &c
	case StationSelection:
		sel := g.d.Rules.Selections[st.Selection]
		p := g.newPhase(PhaseSelection, stageNone, all, dataMsg("station", st.ID, "name"),
			selectionPrompt(st.Selection, sel))
		p.miniGameResults = map[string]Msg{}
		p.count, p.selection, p.selectionID = sel.Count, &sel, st.Selection
	case StationEvent:
		prompts, dealt := g.runEventStation()
		p := g.newPhase(PhaseAck, stageEventReveal, all, dataMsg("station", st.ID, "name"), msg("prompt.eventsDealt"))
		p.prompts, p.newEvents = prompts, dealt
	case StationEreignis:
		ev, details := g.runEreignisStation()
		p := g.newPhase(PhaseAck, stageEreignisReveal, all, dataMsg("station", st.ID, "name"),
			msg("prompt.ereignis", "name", dataMsg("ereignis", ev.ID, "name"),
				"description", dataMsg("ereignis", ev.ID, "description"), "details", list(details)))
		p.ereignis = &EreignisView{ID: ev.ID, Name: ev.Name, Description: ev.Description, Details: details}
	case StationRegatta, StationErgoCup, StationJTFO:
		g.openCompetition()
	}
}

// selectionPrompt explains the selection and the game that comes with it.
func selectionPrompt(id string, sel data.Selection) Msg {
	if mg, kind := sel.MiniGame(); mg != nil {
		return miniGameMsg(kind, "prompt.hoops", "prompt.ergo", "count", sel.Count, "throws", mg.Tries())
	}

	if sel.Murder != nil {
		return msg("prompt.murderSelect", "count", sel.Count, "days", sel.Murder.Days)
	}

	return msg("prompt.selection", "count", sel.Count, "effect", dataMsg("selection", id, "label"))
}

func (g *Game) nextStation() {
	if g.station+1 >= len(g.d.Calendar) {
		g.gameOver()
		return
	}

	g.enterStation(g.station + 1)
}

// afterPhase opens whatever follows a resolved phase.
func (g *Game) afterPhase(p *phase) {
	switch p.kind {
	case PhaseTraining:
		if p.camp != nil && p.camp.Volleyball != nil {
			g.openVolleyball(p)
			return
		}
	case PhaseAck:
		if g.afterAck(p) {
			return
		}
	case PhaseSelection:
		if g.afterSelection(p) {
			return
		}
	case PhaseMurderDay, PhaseMurderClip, PhaseMurderVote:
		g.afterMurderPhase(p)
		return
	case PhaseEventSwap:
		if g.openSwapPhase() {
			return
		}
	case PhaseRegatta:
		g.openResultAck()
		return
	case PhaseDraft:
		if g.nextDraftPick() {
			return
		}
	}

	g.nextStation()
}

// afterSelection opens the mini game results or the Mörderspiel and reports whether it did.
func (g *Game) afterSelection(p *phase) bool {
	if mg, kind := p.selection.MiniGame(); mg != nil {
		g.openMiniGameResult(p, kind)
		return true
	}

	return p.selection.Murder != nil && g.openMurder(p)
}

// afterAck opens what follows an ack phase within the station (Tausch after the event reveal,
// game over or draft after a result) and reports whether it did.
func (g *Game) afterAck(p *phase) bool {
	switch p.stage {
	case stageEventReveal:
		return g.openSwapPhase()
	case stageResult:
		if g.station == len(g.d.Calendar)-1 {
			g.gameOver()
			return true
		}

		return g.openDraft()
	}

	return false
}

func (g *Game) openResultAck() {
	res := g.results[len(g.results)-1]
	g.newPhase(PhaseAck, stageResult, g.allPlayerIDs(),
		msg("title.result", "name", dataMsg("station", g.d.Calendar[res.StationIndex].ID, "name")), msg("prompt.result"))
}

func (g *Game) gameOver() {
	for _, pl := range g.players {
		for _, r := range pl.rowers {
			if r.event != nil && r.event.mission != nil && !r.event.mission.done && !r.event.mission.failed {
				r.event.mission.failed = true
				g.addLog("mission", pl.id, msg("log.missionUnfulfilled", "mission", r.event.mission.text()))
			}
		}
	}

	best := -1
	for _, pl := range g.players {
		if pts := g.points(pl); pts > best {
			best = pts
		}
	}
	var names []string

	for _, pl := range g.players {
		if g.points(pl) == best {
			g.winners = append(g.winners, pl.id)
			names = append(names, pl.name)
		}
	}

	g.over = true
	g.newPhase(PhaseGameOver, stageNone, nil, msg("title.gameOver"),
		msg("prompt.gameOver", "winners", list(names), "count", len(names), "points", best))
	g.addLog("info", "", g.phase.prompt)
}
