package data

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

var (
	validAges     = []string{ageKinder, "b", "a"}
	validGenders  = []string{"w", "m"}
	validWeather  = []string{"regen", "hitze", "wind", "kaelte", "normal"}
	validSeasons  = []string{"fruehling", "sommer", "herbst", "winter"}
	validContexts = []string{"", "ergo", "sprint", "langstrecke"}
	// validPlaces are the places of the Mörderspiel (UI keys murder.place.*).
	validPlaces  = []string{"zelt", "badestelle", "bootssteg", "lagerfeuer", "eisdiele"}
	validScopes  = []string{ScopeWater, ScopeErgo, ScopeAny}
	stationTypes = []string{
		"setup", "training", "event", "ereignis", "regatta", kindErgoCup, "selection", "camp", kindJTFO,
	}
	competitionKinds = []string{"regatta", kindErgoCup, kindJTFO}
	seatsByClass     = map[string]int{"1x": 1, "2x": 2, "4x": 4, "8x": 8, classErgo: 1}
)

const (
	classErgo     = "ergo"    // boat class of ergometer races
	ageKinder     = "kinder"  // the youngest age group
	ergoFourSeats = 4         // crew size of an Ergometer-Vierer
	kindErgoCup   = "ergocup" // competition kind / station type of ergometer cups
	kindJTFO      = "jtfo"    // competition kind / station type of Jugend trainiert für Olympia
)

// rankRanges are the rank (stat sum) ranges per age group, Regelwerk §5.3 / docs/ruderspiel-basiswerte.md.
var rankRanges = map[string][2]int{"a": {84, 100}, "b": {58, 93}, "kinder": {46, 59}}

// problems collects validation findings.
type problems []error

// dataError is one validation finding.
type dataError string

func (e dataError) Error() string { return string(e) }

func (p *problems) addf(format string, args ...any) {
	*p = append(*p, problemf(format, args...))
}

// Validate checks the internal consistency of the data set and returns all problems found.
func (d *Data) Validate() error {
	var p problems

	ids := d.validateRowers(&p)
	boatIDs := d.validateBoats(&p, ids)
	d.validateTrainers(&p, ids, boatIDs)
	d.validateEvents(&p)
	d.validateMissions(&p)
	d.validateBalancing(&p)
	d.validateWinMotivation(&p)
	d.validateCalendar(&p)
	d.validateCompetitions(&p)
	d.validateRules(&p)
	d.validateTrainerMood(&p)

	return errors.Join(p...)
}

// validateRowers checks the rower cards and returns their IDs.
func (d *Data) validateRowers(p *problems) map[string]bool {
	if len(d.Rowers) != 61 {
		p.addf("rowers: want 61, got %d", len(d.Rowers))
	}

	ids := map[string]bool{}
	for _, rw := range d.Rowers {
		if rw.ID == "" || ids[rw.ID] {
			p.addf("rower %q: empty or duplicate id", rw.ID)
		}

		ids[rw.ID] = true
		if !slices.Contains(validAges, rw.Age) || !slices.Contains(validGenders, rw.Gender) {
			p.addf("rower %s: bad age %q or gender %q", rw.ID, rw.Age, rw.Gender)
		}

		sum := 0

		for _, s := range StatNames {
			v, ok := rw.Stats[s]
			if !ok || v < 5 {
				p.addf("rower %s: stat %s missing or < 5 (%d)", rw.ID, s, v)
			}

			sum += v
		}

		if len(rw.Stats) != len(StatNames) {
			p.addf("rower %s: unexpected stats %v", rw.ID, rw.Stats)
		}

		if sum != rw.Rank {
			p.addf("rower %s: stats sum %d != rank %d", rw.ID, sum, rw.Rank)
		}

		if rr, ok := rankRanges[rw.Age]; ok && (rw.Rank < rr[0] || rw.Rank > rr[1]) {
			p.addf("rower %s: rank %d outside %v for age %s", rw.ID, rw.Rank, rr, rw.Age)
		}
	}

	return ids
}

// validateBoats checks the boat cards and returns their IDs.
func (d *Data) validateBoats(p *problems, ids map[string]bool) map[string]bool {
	boatIDs := map[string]bool{}
	starters := map[string]int{}

	for _, boat := range d.Boats {
		if boat.ID == "" || boatIDs[boat.ID] || ids[boat.ID] {
			p.addf("boat %q: empty or duplicate id", boat.ID)
		}

		boatIDs[boat.ID] = true

		checkBoat(p, boat)

		if boat.Starter {
			starters[boat.Class]++
			if starters[boat.Class] == 2 {
				p.addf("boats: more than one starter boat for class %s", boat.Class)
			}
		}
	}

	if d.StarterBoat("8x") == nil {
		p.addf("boats: no starter eight")
	}

	for _, cls := range []string{"1x", "2x", "4x"} {
		if !slices.ContainsFunc(d.Boats, func(b Boat) bool { return b.City && b.Class == cls }) {
			p.addf("boats: no city boat for class %s", cls)
		}
	}

	return boatIDs
}

// checkBoat checks class, value and the city/starter/humanOffer flags of one boat card.
func checkBoat(p *problems, boat Boat) {
	if _, ok := seatsByClass[boat.Class]; !ok || boat.Class == classErgo {
		p.addf("boat %s: bad class %q", boat.ID, boat.Class)
	}

	maxValue := 10
	if boat.Class == "8x" {
		maxValue = 12
	}

	if boat.Value < 0 || boat.Value > maxValue {
		p.addf("boat %s: value %d outside 0..%d", boat.ID, boat.Value, maxValue)
	}

	if (boat.City && (boat.Starter || boat.HumanOffer)) || (boat.Starter && boat.HumanOffer) {
		p.addf("boat %s: city, starter and humanOffer exclude each other", boat.ID)
	}

	if boat.Class == "8x" && !boat.Starter && !boat.HumanOffer {
		p.addf("boat %s: an eight must be a starter or humanOffer boat", boat.ID)
	}
}

// validateTrainers checks the trainer cards; IDs must not collide with rowers or boats.
func (d *Data) validateTrainers(p *problems, ids, boatIDs map[string]bool) {
	if len(d.Trainers) != 10 {
		p.addf("trainers: want 10, got %d", len(d.Trainers))
	}

	for _, tr := range d.Trainers {
		if tr.ID == "" || boatIDs[tr.ID] || ids[tr.ID] {
			p.addf("trainer %q: empty or colliding id", tr.ID)
		}

		if len(tr.Effects) == 0 {
			p.addf("trainer %s: no effects", tr.ID)
		}

		for _, e := range tr.Effects {
			if e.Weather != "" && !slices.Contains(validWeather, e.Weather) {
				p.addf("trainer %s: bad weather %q", tr.ID, e.Weather)
			}

			if !slices.Contains(validContexts, e.Context) {
				p.addf("trainer %s: bad context %q", tr.ID, e.Context)
			}

			for _, a := range e.Ages {
				if !slices.Contains(validAges, a) {
					p.addf("trainer %s: bad age %q", tr.ID, a)
				}
			}
		}
	}
}

// validateEvents checks the event cards and the Ereignisse.
func (d *Data) validateEvents(p *problems) {
	if len(d.Events) < 12 {
		p.addf("events: want at least 12, got %d", len(d.Events))
	}

	types := map[string]bool{}
	fallback := false

	for _, e := range d.Events {
		if types[e.Type] {
			p.addf("event %s: duplicate type", e.Type)
		}

		types[e.Type] = true

		d.validateEventType(p, e)

		if e.Weight > 0 && e.Scope == ScopeAny && e.Context == "" && !conditionalEvents[e.Type] {
			fallback = true
		}
	}

	// The engine's eventDrawable filters the deck per player; without a card that is always
	// drawable the weighted pick could find nothing.
	if len(d.Events) > 0 && !fallback {
		p.addf("events: need a card with scope any and no context (always drawable)")
	}

	for _, t := range []string{"wetter", "wachstum", "phoenix", "tausch", "verdopplung", "seelenzwilling", "mission"} {
		if d.EventType(t) == nil {
			p.addf("events: missing type %s", t)
		}
	}

	d.validateEreignisse(p)
}

// conditionalEvents are event card types that the engine deals only in some situations (a
// mission only while one is achievable, a Seelenzwilling only to a team with two rowers).
var conditionalEvents = map[string]bool{"mission": true, "seelenzwilling": true}

// validateEventType checks one event card type, in particular its scope and data-driven effects.
func (d *Data) validateEventType(p *problems, card EventType) {
	if card.Weight <= 0 {
		p.addf("event %s: weight must be > 0", card.Type)
	}

	if card.Stat != "" && !slices.Contains(StatNames, card.Stat) {
		p.addf("event %s: bad stat %q", card.Type, card.Stat)
	}

	if !slices.Contains(validScopes, card.Scope) {
		p.addf("event %s: bad scope %q", card.Type, card.Scope)
	}

	for s := range card.Stats {
		if !slices.Contains(StatNames, s) {
			p.addf("event %s: bad stat %q", card.Type, s)
		}
	}

	validateEventBonus(p, card)
}

// validateEventBonus checks the condition of an event card's entry bonus.
func validateEventBonus(p *problems, card EventType) {
	for _, w := range card.Weathers {
		if !slices.Contains(validWeather, w) {
			p.addf("event %s: bad weather %q", card.Type, w)
		}
	}

	if len(card.Weathers) > 0 && card.Scope != ScopeWater {
		p.addf("event %s: weather bonus needs scope water", card.Type)
	}

	if !slices.Contains(validContexts, card.Context) {
		p.addf("event %s: bad context %q", card.Type, card.Context)
	}

	if card.Bonus != 0 && card.Scope == ScopeAny && card.Context == "" && len(card.Weathers) == 0 {
		p.addf("event %s: an entry bonus needs a scope, context or weather", card.Type)
	}
}

// validateEreignisse checks the Ereignis deck: effects, scopes and that some card is always
// drawable (a "none" card with scope any).
func (d *Data) validateEreignisse(p *problems) {
	if len(d.Ereignisse) == 0 {
		p.addf("ereignisse: empty")
	}

	fallback := false
	ids := map[string]bool{}

	for _, card := range d.Ereignisse {
		if ids[card.ID] {
			p.addf("ereignis %s: duplicate id", card.ID)
		}

		ids[card.ID] = true

		validateEreignis(p, card)

		if card.Effect == EffNone && card.Scope == ScopeAny {
			fallback = true
		}
	}

	if len(d.Ereignisse) > 0 && !fallback {
		p.addf("ereignisse: need a card with effect none and scope any (always drawable)")
	}
}

// validateEreignis checks one Ereignis card.
func validateEreignis(p *problems, card Ereignis) {
	if card.Weight <= 0 || !ereignisEffects[card.Effect] {
		p.addf("ereignis %s: bad weight or effect %q", card.ID, card.Effect)
	}

	if !slices.Contains(validScopes, card.Scope) {
		p.addf("ereignis %s: bad scope %q", card.ID, card.Scope)
	}

	if waterOnlyEffects[card.Effect] && card.Scope != ScopeWater {
		p.addf("ereignis %s: effect %s needs scope water", card.ID, card.Effect)
	}

	validateEreignisEffect(p, card)
}

// validateEreignisEffect checks the effect-specific fields of one Ereignis card.
func validateEreignisEffect(p *problems, card Ereignis) {
	switch card.Effect {
	case EffTrainingPoints:
		if card.Value <= 0 {
			p.addf("ereignis %s: training_points value must be > 0", card.ID)
		}
	case EffForceWeather:
		if !slices.Contains(validWeather, card.Weather) {
			p.addf("ereignis %s: bad weather %q", card.ID, card.Weather)
		}
	case EffAllStat, EffRandomRowerStat:
		if !slices.Contains(StatNames, card.Stat) {
			p.addf("ereignis %s: bad stat %q", card.ID, card.Stat)
		}
	case EffWeightMod:
		if len(card.Weights) == 0 {
			p.addf("ereignis %s: weight_mod without weights", card.ID)
		}

		for s, w := range card.Weights {
			if !slices.Contains(StatNames, s) || w == 0 {
				p.addf("ereignis %s: bad weight %q: %v", card.ID, s, w)
			}
		}
	}
}

// validateTrainerMood checks the trainer mood random walk.
func (d *Data) validateTrainerMood(p *problems) {
	m := d.Rules.TrainerMood
	if m.Min > 0 || m.Max < 0 || m.Start < m.Min || m.Start > m.Max {
		p.addf("rules: trainerMood needs min <= start <= max and min <= 0 <= max")
	}

	if len(m.Steps) == 0 {
		p.addf("rules: trainerMood has no steps")
	}

	for mood := m.Min; mood <= m.Max; mood++ {
		w, ok := m.Weights[strconv.Itoa(mood)]
		if !ok || len(w) != len(m.Steps) {
			p.addf("rules: trainerMood needs %d weights for mood %d", len(m.Steps), mood)
			continue
		}

		sum := 0

		for _, x := range w {
			if x < 0 {
				p.addf("rules: trainerMood weights must be >= 0 (mood %d)", mood)
			}

			sum += x
		}

		if sum <= 0 {
			p.addf("rules: trainerMood weights for mood %d sum to 0", mood)
		}
	}
}

// validateMissions checks the mission cards.
func (d *Data) validateMissions(p *problems) {
	if len(d.Missions) == 0 {
		p.addf("missions: empty")
	}

	for _, ms := range d.Missions {
		d.validateMissionCondition(p, ms.ID, ms.Condition)

		if ms.Reward.Type != "stat" && ms.Reward.Type != "points" {
			p.addf("mission %s: bad reward type %q", ms.ID, ms.Reward.Type)
		}
	}
}

// validateMissionCondition checks the condition of mission id: type, medal, count and the
// class / kind / competition filters that the engine's competitionMatches understands.
func (d *Data) validateMissionCondition(p *problems, id string, cond MissionCondition) {
	if cond.Type != "medal" && cond.Type != "starts" {
		p.addf("mission %s: bad condition type %q", id, cond.Type)
	}

	if cond.Type == "medal" && cond.Medal != "gold" && cond.Medal != "any" {
		p.addf("mission %s: bad medal %q", id, cond.Medal)
	}

	if cond.Type == "starts" && cond.Count <= 0 {
		p.addf("mission %s: starts count must be > 0", id)
	}

	if _, ok := seatsByClass[cond.Class]; cond.Class != "" && !ok {
		p.addf("mission %s: bad class %q", id, cond.Class)
	}

	if cond.Kind != "" && !slices.Contains(competitionKinds, cond.Kind) {
		p.addf("mission %s: bad kind %q", id, cond.Kind)
	}

	for _, cid := range []string{cond.Competition, cond.Before} {
		if cid != "" && d.Competitions[cid] == nil {
			p.addf("mission %s: unknown competition %q", id, cid)
		}
	}
}

// validateWinMotivation checks the Siegesmotivation rule.
func (d *Data) validateWinMotivation(p *problems) {
	wm := d.Rules.WinMotivation
	if d.Rules.ComebackBoost < 0 {
		p.addf("rules: comebackBoost must be >= 0")
	}

	if wm.Value < 0 || (wm.Value > 0 && (wm.Competitions < 1 || len(wm.Medals) == 0)) {
		p.addf("rules: winMotivation needs value >= 0 and, if > 0, competitions >= 1 and medals")
	}

	for _, m := range wm.Medals {
		if m != "gold" && m != "silber" {
			p.addf("rules: winMotivation: bad medal %q", m)
		}
	}
}

// validateBalancing checks the balancing rules (factors, guest crews).
func (d *Data) validateBalancing(p *problems) {
	if d.Rules.BoatValueFactor < 0 || d.Rules.TrainerFactor < 0 {
		p.addf("rules: boatValueFactor and trainerFactor must be >= 0")
	}

	if d.Rules.BaseStatWeight < 0 {
		p.addf("rules: baseStatWeight must be >= 0")
	}

	for _, s := range StatNames {
		if !slices.Contains(AggModes, d.Rules.CrewAggregation[s]) {
			p.addf("rules: crewAggregation for %s must be one of %v", s, AggModes)
		}
	}

	for s := range d.Rules.CrewAggregation {
		if !slices.Contains(StatNames, s) {
			p.addf("rules: crewAggregation: bad stat %q", s)
		}
	}

	if gs := d.Rules.Guests; gs.Enabled {
		for _, a := range validAges {
			if gs.StatLevel[a] <= 0 {
				p.addf("rules: guests statLevel for %s must be > 0", a)
			}
		}

		if gs.GrowthPerStation < 0 || gs.BoatValue < 0 {
			p.addf("rules: guests growthPerStation and boatValue must be >= 0")
		}
	}

	d.validateGuestClubs(p)
}

// validateGuestClubs checks the guest club catalogue and every race's guest list.
func (d *Data) validateGuestClubs(p *problems) {
	for _, id := range sortedKeys(d.GuestClubs) {
		gc := d.GuestClubs[id]
		if gc.Name == "" {
			p.addf("guests: club %q needs a name", id)
		}

		if gc.Offset < -6 || gc.Offset > 6 {
			p.addf("guests: club %q offset %v out of range [-6, 6]", id, gc.Offset)
		}
	}

	check := func(where string, r Race) {
		if len(r.Guests) > MaxGuestsPerRace {
			p.addf("%s: at most %d guests, got %d", where, MaxGuestsPerRace, len(r.Guests))
		}

		for i, g := range r.Guests {
			if d.GuestClubs[g] == nil {
				p.addf("%s: unknown guest club %q", where, g)
			}

			if slices.Contains(r.Guests[:i], g) {
				p.addf("%s: duplicate guest club %q", where, g)
			}
		}
	}

	for _, cid := range sortedKeys(d.Competitions) {
		c := d.Competitions[cid]
		for _, r := range c.Races {
			check("competitions: "+cid+"/"+r.ID, r)
		}

		for _, v := range sortedKeys(c.Variants) {
			for _, r := range c.Variants[v] {
				check("competitions: "+cid+"/"+v+"/"+r.ID, r)
			}
		}
	}
}

// validateCalendar checks the station sequence.
func (d *Data) validateCalendar(p *problems) {
	if len(d.Calendar) != 53 {
		p.addf("calendar: want 53 stations, got %d", len(d.Calendar))
	}

	stIDs := map[string]bool{}
	events, prevSection := 0, 1

	for si, st := range d.Calendar {
		if stIDs[st.ID] {
			p.addf("station %s: duplicate id", st.ID)
		}

		stIDs[st.ID] = true
		if !slices.Contains(stationTypes, st.Type) {
			p.addf("station %s: bad type %q", st.ID, st.Type)
		}

		if st.Section < prevSection || st.Section > 12 {
			p.addf("station %s: section %d out of order", st.ID, st.Section)
		}

		prevSection = st.Section
		if st.Type == "event" {
			events++
		}

		d.checkStationRefs(p, st)

		if si == 0 && st.Type != "setup" {
			p.addf("calendar must start with setup")
		}
	}

	if len(d.Calendar) == 0 {
		p.addf("calendar: empty")
	} else if last := d.Calendar[len(d.Calendar)-1]; !slices.Contains(competitionKinds, last.Type) {
		p.addf("calendar must end with a competition")
	}

	if len(d.Rules.EventCardsPerStation) != events {
		p.addf("rules: eventCardsPerStation has %d entries for %d event stations",
			len(d.Rules.EventCardsPerStation), events)
	}
}

// checkStationRefs checks that a station's competition or selection exists and fits.
func (d *Data) checkStationRefs(p *problems, station Station) {
	switch {
	case slices.Contains(competitionKinds, station.Type):
		c := d.Competitions[station.Competition]
		if c == nil {
			p.addf("station %s: no competition entry %q", station.ID, station.Competition)
		} else if c.Kind != station.Type {
			p.addf("station %s: competition kind %q != station type %q", station.ID, c.Kind, station.Type)
		}
	case station.Type == "selection":
		d.checkSelection(p, station)
	}

	if station.Camp != "" {
		if _, ok := d.Rules.Camps[station.Camp]; !ok || station.Type != "camp" {
			p.addf("station %s: camp %q needs a camp station and a rules.camps entry", station.ID, station.Camp)
		}
	}
}

// validateCamp checks a camp's points, rower limits and volleyball mini game.
func validateCamp(p *problems, id string, c Camp) {
	if c.Points <= 0 || c.MaxRowers <= 0 || c.MinRowers < 0 || c.MinRowers > c.MaxRowers ||
		c.MinRowers > c.Points {
		p.addf("camp %s: needs points > 0 and 0 <= minRowers <= maxRowers, minRowers <= points", id)
	}

	if c.Volleyball != nil {
		if c.MinRowers == 0 {
			p.addf("camp %s: volleyball needs a team size (minRowers)", id)
		}

		validateMiniGame(p, "camp "+id, MiniGameVolleyball, c.Volleyball)
	}
}

// checkSelection checks the selection of a selection station: a count and either a fixed effect
// or exactly one mini game, valid stats and ages.
func (d *Data) checkSelection(p *problems, station Station) {
	sel, ok := d.Rules.Selections[station.Selection]

	games := 0
	if sel.Hoops != nil {
		games++
	}

	if sel.Ergo != nil {
		games++
	}

	if !ok || sel.Count <= 0 || games > 1 || (len(sel.Effect) == 0) == (games == 0) {
		p.addf("station %s: bad selection %q (needs a count and either effect or one mini game)",
			station.ID, station.Selection)
	}

	if mg, kind := sel.MiniGame(); mg != nil {
		validateMiniGame(p, "selection "+station.Selection, kind, mg)
	}

	if sel.Murder != nil {
		validateMurder(p, "selection "+station.Selection, sel.Murder)
	}

	for st := range sel.Effect {
		if !slices.Contains(StatNames, st) {
			p.addf("station %s: selection %q has bad effect stat %q", station.ID, station.Selection, st)
		}
	}

	for _, a := range sel.Ages {
		if !slices.Contains(validAges, a) {
			p.addf("station %s: selection %q has bad age %q", station.ID, station.Selection, a)
		}
	}
}

// validateMurder checks the days, places and rewards of the Mörderspiel.
func validateMurder(p *problems, where string, m *Murder) {
	if m.Days <= 0 || m.Base <= 0 || m.PerEvening < 0 || m.Bonus < 0 {
		p.addf("%s: murder needs days and base > 0, perEvening and bonus >= 0", where)
	}

	validatePlaces(p, where, m.Places)
}

// validatePlaces checks for at least two known, distinct places.
func validatePlaces(p *problems, where string, places []string) {
	if len(places) < 2 {
		p.addf("%s: murder needs at least two places", where)
	}

	for i, pl := range places {
		if !slices.Contains(validPlaces, pl) || slices.Contains(places[:i], pl) {
			p.addf("%s: murder has an unknown or duplicate place %q", where, pl)
		}
	}
}

// validateMiniGame checks the rewards and the simulated success chance of a mini game; where
// names the selection or camp in messages.
func validateMiniGame(p *problems, where, kind string, mg *MiniGame) {
	if len(mg.Motivation) < 2 || mg.Motivation[0] <= 0 || !slices.IsSorted(mg.Motivation) {
		p.addf("%s: %s needs at least one try and positive, non-decreasing motivation", where, kind)
	}

	c := mg.Chance
	if !slices.Contains(StatNames, c.Stat) || c.PerStat < 0 || c.Min < 0 || c.Min > c.Max || c.Max > 100 {
		p.addf("%s: %s chance needs a stat, perStat >= 0 and 0 <= min <= max <= 100", where, kind)
	}
}

// validateCompetitions checks every competition and its races.
func (d *Data) validateCompetitions(p *problems) {
	for id, comp := range d.Competitions {
		if len(comp.WeatherTable) > 0 {
			if !comp.Water {
				p.addf("competition %s: weatherTable without water", id)
			}

			validWeatherTable(p, "competition "+id, comp.WeatherTable)
		}

		if len(comp.Weights) == 0 {
			p.addf("competition %s: no weights", id)
		}

		if comp.Weights["motivation"] <= 0 {
			p.addf("competition %s: Motivation must count in every competition (weight > 0)", id)
		}

		for s := range comp.Weights {
			if !slices.Contains(StatNames, s) {
				p.addf("competition %s: bad weight stat %q", id, s)
			}
		}

		if !slices.Contains(validContexts, comp.Context) {
			p.addf("competition %s: bad context %q", id, comp.Context)
		}

		for _, races := range d.raceSets(p, id, comp) {
			d.checkRaces(p, id, comp, races)
		}
	}
}

// raceSets returns the race lists of a competition: its races, or one variant per player count.
func (d *Data) raceSets(p *problems, id string, c *Competition) [][]Race {
	if len(c.Variants) == 0 {
		return [][]Race{c.Races}
	}

	raceSets := make([][]Race, 0, MaxPlayers-MinPlayers+1)

	for n := MinPlayers; n <= MaxPlayers; n++ {
		v, ok := c.Variants[d.Rules.JTFOVariants[strconv.Itoa(n)]]
		if !ok {
			p.addf("competition %s: no variant for %d players", id, n)
		}

		raceSets = append(raceSets, v)
	}

	return raceSets
}

// checkRaces checks one race list of competition id.
func (d *Data) checkRaces(p *problems, id string, c *Competition, races []Race) {
	if len(races) == 0 {
		p.addf("competition %s: no races", id)
	}

	raceIDs := map[string]bool{}
	for _, r := range races {
		if raceIDs[r.ID] {
			p.addf("competition %s: duplicate race %s", id, r.ID)
		}

		raceIDs[r.ID] = true

		err := d.checkRace(c, r)
		if err != nil {
			p.addf("competition %s race %s: %v", id, r.ID, err)
		}
	}
}

// validateRules checks the remaining rule numbers.
func (d *Data) validateRules(p *problems) {
	rules := d.Rules
	if rules.TrainingPoints <= 0 {
		p.addf("rules: training points must be > 0")
	}

	validateCamp(p, "default", rules.Camp)

	for id, c := range rules.Camps {
		validateCamp(p, id, c)
	}

	d.validateIncidents(p)

	validWeatherTable(p, "rules", rules.WeatherTable)
	d.validateSeasons(p)

	if rules.Deal.Trainers <= 0 {
		p.addf("rules: bad deal sizes")
	}

	d.validateDealRowers(p)
	d.validateMord(p)
}

// validateMord checks the setup of the stand-alone Mord game for every player count: enough rowers
// and more innocent players than murderers, so that a vote against the murderers can succeed.
func (d *Data) validateMord(p *problems) {
	mord := d.Rules.Mord
	rowers := 0

	for _, r := range d.Rowers {
		if slices.Contains(mord.Ages, r.Age) {
			rowers++
		}
	}

	if pts := mord.Points; min(pts.RowerLeft, pts.RightVote, pts.Escaped) < 0 {
		p.addf("rules: mord points must be >= 0")
	}

	for players := MinMordPlayers; players <= MaxMordPlayers; players++ {
		where := fmt.Sprintf("rules: mord for %d players", players)

		setup, ok := mord.ByPlayers[strconv.Itoa(players)]
		if !ok {
			p.addf("%s: no setup", where)

			continue
		}

		if setup.Murderers < 1 || 2*setup.Murderers >= players {
			p.addf("%s: %d murderers, need at least 1 and less than half of the players", where, setup.Murderers)
		}

		if setup.Days < 1 || setup.Rowers < 1 || players*setup.Rowers > rowers {
			p.addf("%s: bad days or rowers (%d rowers exist)", where, rowers)
		}

		if setup.Victims < 1 || setup.VictimPoints < 0 {
			p.addf("%s: a murderer needs at least one victim per day and no negative points", where)
		}

		if setup.Votes < 2 || setup.Votes > players-setup.Murderers {
			p.addf("%s: %d votes needed, want 2 to the number of innocent players", where, setup.Votes)
		}

		validatePlaces(p, where, setup.Places)
	}
}

// validateDealRowers checks the starting rowers per player count: every age group gets at least
// one rower per gender minimum, and all players together never need more cards than the group has.
func (d *Data) validateDealRowers(p *problems) {
	perAge := map[string]map[string]int{}

	for _, rw := range d.Rowers {
		if perAge[rw.Age] == nil {
			perAge[rw.Age] = map[string]int{}
		}

		perAge[rw.Age][rw.Gender]++
	}

	minG := d.Rules.Deal.MinPerGender

	for players := MinPlayers; players <= MaxPlayers; players++ {
		counts, ok := d.Rules.Deal.RowersByPlayers[strconv.Itoa(players)]
		if !ok {
			p.addf("rules: deal.rowersByPlayers has no entry for %d players", players)

			continue
		}

		for _, age := range validAges {
			want := counts[age]
			if want < 2*minG {
				p.addf("rules: deal for %d players: %d %s rowers, need at least %d", players, want, age, 2*minG)
			}

			if total := perAge[age]["w"] + perAge[age]["m"]; players*want > total {
				p.addf("rules: deal for %d players needs %d %s rowers, only %d exist", players, players*want, age, total)
			}

			for _, g := range validGenders {
				if players*minG > perAge[age][g] {
					p.addf("rules: deal for %d players needs %d %s rowers of gender %s", players, players*minG, age, g)
				}
			}
		}

		if len(counts) != len(validAges) {
			p.addf("rules: deal for %d players: unexpected age groups %v", players, counts)
		}
	}
}

// validateIncidents checks the per-mille incident probabilities: a capsize value for every boat
// size, the Krebs scaling, and Kentern + Material + Krebs (Krebs at its scaling cap, Material also
// with Material Ereignisse) must fit into one d1000.
func (d *Data) validateIncidents(p *problems) {
	inc := d.Rules.Incidents
	if inc.Material < 0 || inc.Krebs < 0 {
		p.addf("rules: incident probabilities must be >= 0")
	}

	validateKrebsScaling(p, inc.KrebsScaling)

	// The scaling clamps every crew's Krebs chance to Max, whatever base an Ereignis sets.
	krebs, material := inc.KrebsScaling.Max, d.maxMaterialChance(p, inc.Material)

	validateKentern(p, inc.KenternBySeats, material+krebs)
}

// validateKrebsScaling checks the Krebs scaling parameters.
func validateKrebsScaling(p *problems, ks KrebsScaling) {
	if ks.TechnikPerSeat <= 0 {
		p.addf("rules: krebsScaling.technikPerSeat must be > 0")
	}

	if ks.Min < 0 || ks.Min > ks.Max {
		p.addf("rules: krebsScaling needs 0 <= min <= max")
	}

	for _, seats := range []int{1, 2, 4, 8} {
		if v, ok := ks.SeatPercent[seats]; !ok || v <= 0 {
			p.addf("rules: krebsScaling.seatPercent needs a value > 0 for %d seats", seats)
		}
	}
}

// maxMaterialChance checks the per-mille values of the Krebs and Material Ereignisse and returns
// the highest Material chance, starting from the base value.
func (d *Data) maxMaterialChance(p *problems, material int) int {
	for _, e := range d.Ereignisse {
		if e.Effect != EffKrebsChance && e.Effect != EffMaterialChance {
			continue
		}

		if e.Value < 0 || e.Value > 1000 {
			p.addf("ereignis %s: %s %d ‰ outside 0..1000", e.ID, e.Effect, e.Value)
		}

		if e.Effect == EffMaterialChance {
			material = max(material, e.Value)
		}
	}

	return material
}

// validateKentern checks the capsize values per boat size and that, together with the other
// incidents' worst case, they fit into one d1000.
func validateKentern(p *problems, kenternBySeats map[int]int, others int) {
	for seats := range kenternBySeats {
		if !slices.Contains([]int{1, 2, 4, 8}, seats) {
			p.addf("rules: kenternBySeats has unknown boat size %d", seats)
		}
	}

	for _, seats := range []int{1, 2, 4, 8} {
		k, ok := kenternBySeats[seats]
		if !ok || k < 0 {
			p.addf("rules: kenternBySeats needs a value >= 0 for %d seats", seats)
		}

		if k+others > 1000 {
			p.addf("rules: incident probabilities for %d seats exceed 1000 ‰", seats)
		}
	}
}

// checkRace validates a race spec and that it is fillable from the full rower set.
func (d *Data) checkRace(c *Competition, r Race) error {
	err := checkRaceSpec(c, r)
	if err != nil {
		return err
	}

	return d.checkRaceFillable(r)
}

// checkRaceSpec validates class, seats, age groups and genders of a race.
func checkRaceSpec(comp *Competition, race Race) error {
	seats, ok := seatsByClass[race.Class]
	if !ok {
		return problemf("bad class %q", race.Class)
	}

	// Ergo races are singles or, at the Osnabrücker Ergo-Cup, fours.
	if race.Seats != seats && (race.Class != classErgo || race.Seats != ergoFourSeats) {
		return problemf("seats %d != %d for class %s", race.Seats, seats, race.Class)
	}

	if (race.Class == classErgo) != (comp.Kind == kindErgoCup) {
		return dataError("ergo class only in ergo cups")
	}

	if len(race.Ages) == 0 || len(race.Genders) == 0 {
		return dataError("no ages or genders")
	}

	for _, a := range race.Ages {
		if !slices.Contains(validAges, a) {
			return problemf("bad age %q", a)
		}
	}

	for _, g := range race.Genders {
		if !slices.Contains(validGenders, g) {
			return problemf("bad gender %q", g)
		}
	}

	if race.Mixed && (len(race.Genders) < 2 || len(race.Ages) < 2) {
		return dataError("mixed race needs two genders and two ages")
	}

	return checkRaceCox(comp, race)
}

// checkRaceCox validates a race's cox mode: only water fours and eights row with a cox, and a
// Kinder four always does.
func checkRaceCox(comp *Competition, race Race) error {
	switch race.Cox {
	case "":
	case CoxRequired, CoxOptional:
		if !comp.Water || (race.Class != "4x" && race.Class != "8x") {
			return problemf("cox %q only on water 4x/8x races", race.Cox)
		}
	default:
		return problemf("bad cox %q", race.Cox)
	}

	kinderFour := comp.Water && race.Class == "4x" && slices.Equal(race.Ages, []string{ageKinder})
	if kinderFour && race.Cox != CoxRequired {
		return dataError("Kinder 4x must require a cox")
	}

	return nil
}

// checkRaceFillable checks that the full rower set has enough eligible rowers for the race.
func (d *Data) checkRaceFillable(race Race) error {
	eligible, girls, boys := 0, 0, 0
	ages := map[string]bool{}

	for _, rw := range d.Rowers {
		if slices.Contains(race.Ages, rw.Age) && slices.Contains(race.Genders, rw.Gender) {
			eligible++

			ages[rw.Age] = true
			if rw.Gender == "w" {
				girls++
			} else {
				boys++
			}
		}
	}

	if eligible < race.Seats {
		return problemf("not fillable: %d eligible rowers for %d seats", eligible, race.Seats)
	}

	if race.Mixed && (girls == 0 || boys == 0 || len(ages) < 2) {
		return dataError("mixed race not fillable")
	}

	return nil
}

// problemf formats a single validation finding.
func problemf(format string, args ...any) error {
	return dataError(fmt.Sprintf(format, args...))
}

// validWeatherTable checks a weather table: at least one entry, all known weathers.
func validWeatherTable(p *problems, where string, table []string) {
	if len(table) == 0 {
		p.addf("%s: empty weatherTable", where)
	}

	for _, w := range table {
		if !slices.Contains(validWeather, w) {
			p.addf("%s: bad weather %q", where, w)
		}
	}
}

// validateSeasons checks that every calendar section has a season and that cards only exclude
// known seasons.
func (d *Data) validateSeasons(p *problems) {
	for _, st := range d.Calendar {
		if s := d.Season(st.Section); !slices.Contains(validSeasons, s) {
			p.addf("rules: sectionSeasons: section %d has bad season %q", st.Section, s)
		}
	}

	for _, e := range d.Events {
		for _, s := range e.NotInSeasons {
			if !slices.Contains(validSeasons, s) {
				p.addf("event %s: bad season %q", e.Type, s)
			}
		}
	}

	for _, e := range d.Ereignisse {
		for _, s := range e.NotInSeasons {
			if !slices.Contains(validSeasons, s) {
				p.addf("ereignis %s: bad season %q", e.ID, s)
			}
		}
	}
}
