package engine

import (
	"math"
	"slices"

	"ruderspiel/internal/data"
)

// scoreEntry computes an entry without incident:
// total = round(seats × Σ weight·aggregate) + cox part + boat + (trainer effect + trainer mood) ×
// scale + trainer age bonus + event bonuses. See CrewValue and CoxValue.
func (g *Game) scoreEntry(cs *compState, race RaceSpec, re raceEntry) EntryResult {
	er := EntryResult{PlayerID: re.pl.id}
	crew := make([]Stats, 0, len(re.rowers))

	for _, r := range re.rowers {
		er.RowerIDs = append(er.RowerIDs, r.id)
		crew = append(crew, r.effectiveStats())

		if r.event != nil {
			er.EventBonus += eventBonus(r.event.def, cs)
		}
	}

	er.Crew = int(math.Round(CrewValue(g.d, cs.weights, crew)))

	bt := re.boat
	if race.Class == Boat8x {
		bt = re.pl.bestBoat(Boat8x) // eights are not chosen: the best own eight rows
	}

	er.BoatValue = g.d.Rules.BoatPart(g.boatValue(cs, race, bt), race.Seats)
	if bt != nil {
		er.BoatID = bt.id
	}

	if re.trainer != nil {
		er.TrainerID = re.trainer.def.ID
		er.Trainer = g.d.Rules.TrainerPart(trainerEffect(re.trainer, cs)+g.mood[re.trainer.def.ID], race.Seats) +
			g.trainerAgeBonus(re.trainer, cs, re.rowers)
	}

	if re.cox != nil {
		er.CoxIDs = []string{re.cox.id}
		er.Cox = int(math.Round(CoxValue(g.d, cs.weights, re.cox.effectiveStats())))
	}

	er.Total = er.Crew + er.Cox + er.BoatValue + er.Trainer + er.EventBonus

	return er
}

// CoxValue is the unrounded cox part of an entry: coxFactor × (w_technik × Technik +
// w_motivation × Motivation) of the cox, with the stats as they count (Siegesmotivation
// included). No other stat of the cox counts.
func CoxValue(d *data.Data, weights map[Stat]float64, cox Stats) float64 {
	return d.Rules.CoxFactor * (weights[StatTechnik]*float64(cox[StatTechnik]) +
		weights[StatMotivation]*float64(cox[StatMotivation]))
}

// CrewValue is the unrounded crew part of an entry: seats × Σ_s weight_s × A_s, where A_s
// aggregates stat s over the crew as rules.json crewAggregation says (mean, median, …) and seats
// is the crew size. The seats factor keeps crew scores on a per-boat scale (like the old sum over
// rowers), so per-seat boat and trainer scaling, guest crews and JTFO team totals stay
// comparable; a single sculler scores Σ weight × stat. Stats are visited in AllStats order and
// medians sort copies, so the float result is deterministic. crew holds the stats as they count
// (current value plus Siegesmotivation).
func CrewValue(d *data.Data, weights map[Stat]float64, crew []Stats) float64 {
	if len(crew) == 0 {
		return 0
	}

	vals := make([]float64, len(crew))
	total := 0.0

	for _, s := range AllStats {
		w := weights[s]
		if w == 0 {
			continue
		}

		for i, st := range crew {
			vals[i] = float64(st[s])
		}

		total += w * Aggregate(Aggregation(d.Rules.CrewAggregation[string(s)]), vals)
	}

	return float64(len(crew)) * total
}

// Aggregate combines one stat of a crew's rowers by mode. It sorts vals in place; an unknown
// mode (prevented by data validation) is the mean.
func Aggregate(mode Aggregation, vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}

	slices.Sort(vals)

	sum := 0.0
	for _, v := range vals {
		sum += v
	}

	mean := sum / float64(len(vals))

	n := len(vals)

	median := vals[n/2]
	if n%2 == 0 {
		median = (vals[n/2-1] + vals[n/2]) / 2
	}

	switch mode {
	case AggMedian:
		return median
	case AggMeanMedian:
		return (mean + median) / 2
	case AggMedianMax:
		return (median + vals[n-1]) / 2
	default:
		return mean
	}
}

// eventBonus is a rower's event card bonus at a competition: the card's Bonus when the competition
// matches its scope, context and (if any) weathers.
func eventBonus(def *data.EventType, cs *compState) int {
	if def.Bonus == 0 || !data.ScopeMatches(def.Scope, cs.def) {
		return 0
	}

	if def.Context != "" && def.Context != cs.def.Context {
		return 0
	}

	if len(def.Weathers) > 0 && !slices.Contains(def.Weathers, string(cs.weather)) {
		return 0
	}

	return def.Bonus
}

func (g *Game) boatValue(cs *compState, race RaceSpec, bt *boat) int {
	switch {
	case race.Class == BoatErgo:
		return 0
	case bt == nil:
		if race.LoanBoat {
			return g.d.Rules.LoanBoatValue
		}

		return 0
	}

	v := bt.value
	if bt.city {
		v += cs.cityBoatMod
	}

	return max(v, 0)
}

// trainerEffect sums the trainer's per-seat effects (not the age bonuses) matching the
// competition's weather and context.
func trainerEffect(t *trainer, cs *compState) int {
	total := 0

	for _, e := range t.def.Effects {
		if len(e.Ages) == 0 && effectMatches(e, cs) {
			total += e.Value
		}
	}

	return total
}

// trainerAgeBonus is the trainer's age bonus in an entry: each matching age effect counts per
// crew rower of one of its ages (rules.json trainerPerSeat, × trainerFactor); the sum is rounded
// once.
func (g *Game) trainerAgeBonus(t *trainer, cs *compState, rowers []*rower) int {
	total := 0.0

	for _, e := range t.def.Effects {
		if len(e.Ages) == 0 || !effectMatches(e, cs) {
			continue
		}

		n := 0

		for _, r := range rowers {
			if slices.Contains(e.Ages, string(r.age)) {
				n++
			}
		}

		total += float64(e.Value) * g.d.Rules.TrainerAgeScale(n)
	}

	return int(math.Round(total))
}

func effectMatches(e data.TrainerEffect, cs *compState) bool {
	return (e.Weather == "" || Weather(e.Weather) == cs.weather) &&
		(e.Context == "" || e.Context == cs.def.Context)
}

// rankEntries assigns places and medals in place and sorts the entries by place. A medal counts
// once per rower of the crew and once per cox (Medals), so crew boats win more medals than singles.
// Finishers (clean or Krebs) are ranked by total with competition ranking (1,1,3). Capsized
// crews share the place after all finishers and get no medal. Material damage = DNF (place 0).
func rankEntries(es []EntryResult) {
	var finishers, capsized, dnf []EntryResult

	for _, e := range es {
		switch e.Incident {
		case IncidentKentern:
			capsized = append(capsized, e)
		case IncidentMaterial:
			dnf = append(dnf, e)
		default:
			finishers = append(finishers, e)
		}
	}

	slices.SortStableFunc(finishers, func(a, b EntryResult) int { return b.Total - a.Total })

	for pos := range finishers {
		if pos > 0 && finishers[pos].Total == finishers[pos-1].Total {
			finishers[pos].Place = finishers[pos-1].Place
		} else {
			finishers[pos].Place = pos + 1
		}

		switch finishers[pos].Place {
		case 1:
			finishers[pos].Medal = MedalGold
		case 2:
			finishers[pos].Medal = MedalSilver
		default:
			finishers[pos].Medal = MedalNone
		}

		finishers[pos].Medals = 0
		if finishers[pos].Medal != MedalNone {
			finishers[pos].Medals = max(1, len(finishers[pos].RowerIDs)) + len(finishers[pos].CoxIDs)
		}
	}

	for i := range capsized {
		capsized[i].Place = len(finishers) + 1
		capsized[i].Medal, capsized[i].Medals = MedalNone, 0
	}

	for i := range dnf {
		dnf[i].Place = 0
		dnf[i].Medal, dnf[i].Medals = MedalNone, 0
	}

	out := append(append(finishers, capsized...), dnf...)
	copy(es, out)
}

// EstimateEntry returns the expected score of a hypothetical entry in the currently open
// competition (no randomness, no incident). It returns 0 if no competition is open or the
// player, race, rowers, boat, trainer or cox are unknown. Eligibility is not checked; use it for
// lineup estimates in bots and the UI. coxID may be empty (no cox).
func EstimateEntry(g *Game, playerID, raceID string, rowerIDs []string, boatID, trainerID, coxID string) int {
	if g.phase == nil || g.phase.comp == nil {
		return 0
	}

	cs := g.phase.comp
	pl := g.playerByID(playerID)

	race := cs.race(raceID)
	if pl == nil || race == nil {
		return 0
	}

	re := raceEntry{pl: pl, trainer: pl.trainer(trainerID)}
	if boatID != "" {
		if re.boat = pl.boat(boatID); re.boat == nil {
			return 0
		}
	}

	if trainerID != "" && re.trainer == nil {
		return 0
	}

	if coxID != "" {
		if re.cox = pl.rower(coxID); re.cox == nil {
			return 0
		}
	}

	for _, id := range rowerIDs {
		r := pl.rower(id)
		if r == nil {
			return 0
		}

		re.rowers = append(re.rowers, r)
	}

	return g.scoreEntry(cs, *race, re).Total
}

// ageRank ranks age groups from youngest to oldest.
var ageRank = map[AgeGroup]int{AgeKinder: 0, AgeB: 1, AgeA: 2}

// GuestCrews returns the guest crews (real clubs, Gastmannschaften) of a race with their totals,
// strongest-listed first, or nil when the game plays without guests (Config.Guests, rules.json
// guests.enabled) or the race lists none. A guest rower has every stat at the level of the race's
// oldest allowed age group plus season growth, the competition and race offsets and the club's
// own offset; its boat is valued like a player boat. Since all rowers of a guest crew are equal,
// every crew aggregate equals the level and the crew part is round(seats × Σ weight × level) with
// the effective weights (baseStatWeight included, Ereignis weight modifiers not).
func GuestCrews(d *data.Data, guests bool, comp *data.Competition, station int, race RaceSpec) []GuestCrew {
	return guestCrews(d, guests, comp, station, race, 0)
}

// guestCrews is GuestCrews with an extra stat level offset (Ereignis guest modifiers).
func guestCrews(
	d *data.Data, guests bool, comp *data.Competition, station int, race RaceSpec, mod float64,
) []GuestCrew {
	gc := d.Rules.Guests
	if !guests || !gc.Enabled || len(race.Ages) == 0 || len(race.GuestIDs) == 0 {
		return nil
	}

	oldest := race.Ages[0]
	for _, a := range race.Ages {
		if ageRank[a] > ageRank[oldest] {
			oldest = a
		}
	}

	base := gc.StatLevel[string(oldest)] + gc.GrowthPerStation*float64(station) +
		comp.GuestOffset + race.GuestOffset + mod

	weights := d.StatWeights(comp)

	wsum := 0.0
	for _, st := range data.StatNames {
		wsum += weights[st]
	}

	boat := 0

	switch race.Class {
	case BoatErgo:
	case Boat8x:
		if sb := d.StarterBoat(string(Boat8x)); sb != nil {
			boat = sb.Value
		}
	default:
		boat = gc.BoatValue
	}

	boatPart := d.Rules.BoatPart(boat, race.Seats)

	out := make([]GuestCrew, 0, len(race.GuestIDs))

	for _, id := range race.GuestIDs {
		club := d.GuestClubs[id]
		if club == nil {
			continue
		}

		crew := math.Round(float64(race.Seats) * wsum * (base + club.Offset))
		out = append(out, GuestCrew{Name: club.Name, Score: int(crew) + boatPart})
	}

	return out
}

// guestEntries builds the result rows of a race's guest crews.
func (g *Game) guestEntries(cs *compState, race RaceSpec) []EntryResult {
	crews := guestCrews(g.d, g.cfg.Guests, cs.def, cs.station, race, cs.guestMod)
	out := make([]EntryResult, 0, len(crews))

	for _, c := range crews {
		out = append(out, EntryResult{Guest: c.Name, RowerIDs: []string{}, Crew: c.Score, Total: c.Score})
	}

	return out
}
