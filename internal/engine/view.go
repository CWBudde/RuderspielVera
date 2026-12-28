package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ruderspiel/internal/data"
)

// View returns the game as seen by one player. Other players' pending decisions and secret
// mission texts are never included.
func (g *Game) View(playerID string) GameView {
	gv := GameView{
		GameID:           g.cfg.GameID,
		You:              playerID,
		Current:          g.station,
		Phase:            g.CurrentPhase(playerID),
		ActiveEreignisse: g.activeEreignisse(),
		Log:              g.Log(),
		Winners:          g.Winners(),
		Guests:           g.cfg.Guests,
		Mode:             g.cfg.Mode,
	}
	for i, st := range g.d.Calendar {
		sv := StationView{
			ID: st.ID, Index: i, Section: st.Section, Type: StationType(st.Type), Name: st.Name, Info: st.Info,
		}
		if c := g.d.Competitions[st.Competition]; c != nil {
			sv.Venue, sv.Distance = c.Venue, c.Distance
		}

		gv.Calendar = append(gv.Calendar, sv)
	}

	for _, pl := range g.players {
		_, decided := g.phase.decisions[pl.id]

		ps := PlayerSummary{
			ID: pl.id, Name: pl.name, IsBot: pl.isBot, Gold: pl.gold, Silver: pl.silver, Points: g.points(pl),
			Decided:  decided || !g.phase.isRequired(pl.id),
			Rowers:   []RowerView{},
			Boats:    []BoatView{},
			Trainers: []TrainerView{},
		}
		for _, r := range pl.rowers {
			ps.Rowers = append(ps.Rowers, rowerView(r, pl.id == playerID))
		}

		for _, b := range pl.boats {
			ps.Boats = append(ps.Boats, boatView(b))
		}

		for _, t := range pl.trainers {
			ps.Trainers = append(ps.Trainers, g.trainerView(t.def))
		}

		gv.Players = append(gv.Players, ps)
	}

	if n := len(g.results); n > 0 {
		last := cloneResult(g.results[n-1])
		gv.LastResult = &last
	}

	fillNil(&gv)

	return gv
}

// CurrentPhase returns what the open phase asks of the given player.
func (g *Game) CurrentPhase(playerID string) PhaseView {
	p := g.phase
	_, decided := p.decisions[playerID]

	pv := PhaseView{
		ID: p.id, Kind: p.kind, Title: p.title, Prompt: p.prompt,
		Points: p.points, MinRowers: p.minRowers, MaxRowers: p.maxRowers, Count: p.count,
		Waiting: p.kind != PhaseGameOver && (decided || !p.isRequired(playerID)),
	}
	if m, ok := p.prompts[playerID]; ok {
		pv.Prompt = m
	}

	if p.selection != nil {
		g.fillSelectionView(&pv, playerID)
	}

	if p.murder != nil {
		pv.Murder = p.murder.view(playerID)
	}

	if p.swap != nil {
		pv.SwapRowerID = p.swap[playerID]
	}

	if cs := p.comp; cs != nil {
		pv.Competition = &CompetitionView{
			ID: cs.def.ID, Name: cs.name, Kind: StationType(cs.def.Kind), Weights: maps.Clone(cs.weights),
			CrewAggregation: g.crewAggregation(),
			Races:           g.raceViews(cs, g.playerByID(playerID)), Weather: cs.weather, TeamEvent: cs.team(),
			Notes: slices.Clone(cs.notes), Context: cs.def.Context, CityBoatMod: cs.cityBoatMod,
			Venue: cs.def.Venue, Distance: cs.def.Distance,
		}
	}

	if p.kind == PhaseDraft && g.draft != nil {
		g.fillDraftView(&pv, playerID)
	}

	pv.Stage = stageNames[p.stage]
	pv.NewEvents = g.newEventViews(playerID)

	if p.ereignis != nil {
		e := *p.ereignis
		pv.Ereignis = &e
	}

	return pv
}

// fillSelectionView adds the open selection station's effect, age filter, mini game and the
// number of rowers the player has to pick.
func (g *Game) fillSelectionView(pv *PhaseView, playerID string) {
	p := g.phase
	pv.SelectionEffect = p.selection.Label
	pv.SelectionID = p.selectionID

	if mg, kind := p.selection.MiniGame(); mg != nil {
		pv.MiniGame = &MiniGameView{
			Game: kind, Tries: mg.Tries(), Rewards: slices.Clone(mg.Motivation), Stat: Stat(mg.Chance.Stat),
		}
	}

	for _, a := range p.selection.Ages {
		pv.SelectionAges = append(pv.SelectionAges, AgeGroup(a))
	}

	if pl := g.playerByID(playerID); pl != nil {
		pv.Count = selectionWant(pl, p)
	}

	if team, ok := p.team[playerID]; ok {
		pv.Team = slices.Clone(team)
		pv.Count = len(team)
	}
}

// fillDraftView adds the draft offer (plus the personal cards for the player on turn), the pick
// order and the current turn.
func (g *Game) fillDraftView(pv *PhaseView, playerID string) {
	for _, c := range g.draft.offer {
		pv.DraftOffer = append(pv.DraftOffer, g.draftCardView(c))
	}

	if g.draft.order[g.draft.turn] == playerID {
		for _, c := range g.draft.personal {
			dc := g.draftCardView(c)
			dc.Personal = true
			pv.DraftOffer = append(pv.DraftOffer, dc)
		}
	}

	pv.DraftOrder = slices.Clone(g.draft.order)
	pv.DraftTurn = g.draft.turn
}

// newEventViews returns the event cards the player's rowers got in this phase (nil if none).
func (g *Game) newEventViews(playerID string) []EventCardView {
	pl := g.playerByID(playerID)
	if pl == nil {
		return nil
	}

	var out []EventCardView

	for _, id := range g.phase.newEvents[playerID] {
		if r := pl.rower(id); r != nil && r.event != nil {
			out = append(out, *rowerView(r, true).Event)
		}
	}

	return out
}

var stageNames = map[stage]PhaseStage{
	stageSetup: StageSetup, stageEventReveal: StageEvent, stageEreignisReveal: StageEreignis, stageResult: StageResult,
	stageMiniGame: StageMiniGame, stageMurder: StageMurder,
}

// raceViews returns the open competition's races with the scoring hints for client estimates.
// raceViews returns the races of a competition as the viewer sees them: the fixed boat value of an
// eight race is the viewer's best own eight (the starter eight for spectators).
func (g *Game) raceViews(cs *compState, viewer *player) []RaceSpec {
	races := slices.Clone(cs.races)
	for i := range races {
		race := &races[i]
		race.Ages, race.Genders = slices.Clone(race.Ages), slices.Clone(race.Genders)
		race.BoatScale = g.d.Rules.BoatScale(race.Seats)

		race.TrainerScale = g.d.Rules.TrainerScale(race.Seats)
		if race.Cox != "" {
			race.CoxScale = g.d.Rules.CoxFactor
		}

		switch {
		case race.Class == BoatErgo:
			race.BoatScale = 0
		case race.Class == Boat8x:
			if viewer != nil {
				race.FixedBoatValue = g.boatValue(cs, *race, viewer.bestBoat(Boat8x))
			} else if sb := g.d.StarterBoat(string(Boat8x)); sb != nil {
				race.FixedBoatValue = sb.Value
			}
		case race.LoanBoat:
			race.FixedBoatValue = g.boatValue(cs, *race, nil)
		}

		race.Guests = guestCrews(g.d, g.cfg.Guests, cs.def, cs.station, *race, cs.guestMod)
	}

	return races
}

func rowerView(rw *rower, owner bool) RowerView {
	view := RowerView{
		ID: rw.id, Name: rw.name, Age: rw.age, Gender: rw.gender, Stats: rw.effectiveStats(), Base: rw.base.clone(),
		ArtKey: rw.artKey, WinMotivation: rw.winBonus, WinMotivationLeft: rw.winLeft,
	}
	if rw.event != nil {
		ev := &EventCardView{
			Type: rw.event.def.Type, Name: rw.event.def.Name, Description: rw.event.def.Description, RowerID: rw.id,
			Spent: rw.event.spent,
		}
		if p := rw.event.partner; p != nil {
			ev.PartnerID, ev.PartnerName = p.id, p.name
		}

		if ms := rw.event.mission; ms != nil && (owner || ms.done || ms.failed) {
			ev.Mission = &MissionView{
				ID: ms.def.ID, RowerName: rw.name, Text: strings.ReplaceAll(ms.def.Text, "{name}", rw.name),
				Reward: ms.def.RewardText, Done: ms.done, Failed: ms.failed,
			}
		}

		view.Event = ev
	}

	return view
}

func boatView(b *boat) BoatView {
	return BoatView{ID: b.id, DefID: b.defID, Name: b.name, Class: b.class, Value: b.value, City: b.city, ArtKey: b.artKey}
}

// trainerView is a trainer card with its current mood (Laune) in this game.
func (g *Game) trainerView(t *data.Trainer) TrainerView {
	v := trainerView(t)
	v.Mood = g.mood[t.ID]
	v.MoodTrend = g.mood[t.ID] - g.prevMood[t.ID]

	return v
}

// trainerView is the static trainer card (mood 0, e.g. in the catalog).
func trainerView(t *data.Trainer) TrainerView {
	v := TrainerView{
		ID: t.ID, Name: t.Name, Ability: t.Ability, Description: t.Description, ArtKey: t.ArtKey,
		Effects: []TrainerEffect{},
	}
	for _, e := range t.Effects {
		te := TrainerEffect{Weather: Weather(e.Weather), Context: e.Context, Value: e.Value}
		for _, a := range e.Ages {
			te.Ages = append(te.Ages, AgeGroup(a))
		}

		v.Effects = append(v.Effects, te)
	}

	return v
}

func (g *Game) draftCardView(c poolCard) DraftCard {
	dc := DraftCard{ID: c.id(), Kind: c.kind()}
	switch {
	case c.rower != nil:
		rv := rowerView(c.rower, false)
		dc.Rower = &rv
	case c.boat != nil:
		bv := boatView(c.boat)
		dc.Boat = &bv
	default:
		tv := g.trainerView(c.trainer.def)
		dc.Trainer = &tv
	}

	return dc
}

// Catalog returns the static card data (GET /api/catalog).
func Catalog() (CatalogView, error) {
	d, err := data.Load()
	if err != nil {
		return CatalogView{}, fmt.Errorf("rule data: %w", err)
	}

	var cv CatalogView
	for i := range d.Rowers {
		cv.Rowers = append(cv.Rowers, rowerView(newRowerFromData(&d.Rowers[i]), false))
	}

	for _, b := range d.Boats {
		cv.Boats = append(cv.Boats, BoatView{
			ID: b.ID, DefID: b.ID, Name: b.Name, Class: BoatClass(b.Class), Value: b.Value,
			City: b.City, ArtKey: b.ArtKey,
		})
	}

	for i := range d.Trainers {
		cv.Trainers = append(cv.Trainers, trainerView(&d.Trainers[i]))
	}

	for _, e := range d.Events {
		cv.Events = append(cv.Events, EventTypeView{Type: e.Type, Name: e.Name, Description: e.Description})
	}

	fillNil(&cv)

	return cv, nil
}

// crewAggregation returns rules.json crewAggregation as contract types.
func (g *Game) crewAggregation() map[Stat]Aggregation {
	out := make(map[Stat]Aggregation, len(AllStats))
	for _, s := range AllStats {
		out[s] = Aggregation(g.d.Rules.CrewAggregation[string(s)])
	}

	return out
}
