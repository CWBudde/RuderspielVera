package bot

import (
	"maps"
	"math"
	"slices"

	"ruderspiel/internal/engine"
)

// ---------- regatta / ergo cup / JTFO ----------

func (b *brain) regatta() (string, []engine.Entry) {
	c := b.currentComp()
	me := teamOf(b.me)

	jitter := 0.0
	if b.p != Taktiker {
		jitter = 2
	}

	trainer := b.bestTrainer(me, c, jitter)
	pr, pl := b.lineup(me, c, b.estimateField(c), trainer, b.p.passes())

	return trainer, pr.entries(pl)
}

// ---------- training, camp, selection ----------

// start is one planned start of a rower in an upcoming competition.
type start struct {
	k    int            // index into the upcoming competitions
	race int            // race index, -1 for the team score of a team competition
	crew []engine.Stats // the planned crew's stats (shared by all its starts)
	seat int            // the rower's index in crew
	size int            // medals the start wins per placement: crew size, or the team size
}

// outlook is the planned lineup for the next few competitions, used to value stat gains.
type outlook struct {
	comps  []*compModel
	fields []*field
	scores [][]float64 // per comp: per race score, the last index holds the team total
	starts map[string][]start
}

func (b *brain) outlook(n int) *outlook {
	ol := &outlook{comps: b.upcoming(n), starts: map[string][]start{}}

	me := teamOf(b.me)
	for ci, c := range ol.comps {
		f := b.estimateField(c)
		pr, pl := b.lineup(me, c, f, "", b.p.passes())
		ol.fields = append(ol.fields, f)
		sc := make([]float64, len(c.races)+1)
		total, teamSize := 0.0, 0

		for race, crew := range pl.crew {
			if crew != nil {
				teamSize += pr.medals(race, crew)
			}
		}

		for race, crew := range pl.crew {
			if crew == nil {
				continue
			}

			sc[race] = pl.score[race]

			total += pl.score[race]

			stats := make([]engine.Stats, len(crew))
			for i, x := range crew {
				stats[i] = pr.rowers[x].Stats
			}

			for i, x := range crew {
				id := pr.rowers[x].ID
				ol.starts[id] = append(ol.starts[id],
					start{k: ci, race: race, crew: stats, seat: i, size: pr.medals(race, crew)})

				if c.team() { // JTFO: the race medal plus the team medal
					ol.starts[id] = append(ol.starts[id], start{k: ci, race: -1, crew: stats, seat: i, size: teamSize})
				}
			}
		}

		sc[len(c.races)] = total
		ol.scores = append(ol.scores, sc)
	}

	return ol
}

func (o *outlook) cur(st start) float64 {
	if st.race < 0 {
		return o.scores[st.k][len(o.scores[st.k])-1]
	}

	return o.scores[st.k][st.race]
}

func (o *outlook) add(st start, delta float64) {
	if st.race < 0 {
		o.scores[st.k][len(o.scores[st.k])-1] += delta
	} else {
		o.scores[st.k][st.race] += delta
	}
}

// gain values a stat change of one rower: expected medal points over the outlook plus a small
// raw term so that non-starters still develop sensibly.
func (b *brain) gain(ol *outlook, rowerID string, delta engine.Stats) float64 {
	val := 0.0

	for k, c := range ol.comps {
		w := 0.0
		for _, s := range engine.AllStats {
			w += c.weights[s] * float64(delta[s])
		}

		val += rawEps * lookahead[k] * w
	}

	for _, st := range ol.starts[rowerID] {
		w := b.crewDelta(ol.comps[st.k], st, delta)
		if w == 0 {
			continue
		}

		opps := ol.fields[st.k].team
		if st.race >= 0 {
			opps = ol.fields[st.k].race[st.race]
		}

		cur := ol.cur(st)
		val += lookahead[st.k] * (b.expMedals(cur+w, opps, st.size) - b.expMedals(cur, opps, st.size))
	}

	return val * (1 + b.noise[rowerID])
}

// crewDelta is how much the crew part of a planned start changes when its rower gains delta
// (crew aggregates are not additive: a median only moves for a middle rower).
func (b *brain) crewDelta(c *compModel, st start, delta engine.Stats) float64 {
	crew := slices.Clone(st.crew)

	changed := maps.Clone(crew[st.seat])
	for s, d := range delta {
		changed[s] += d
	}

	crew[st.seat] = changed

	return engine.CrewValue(b.d, c.weights, crew) - engine.CrewValue(b.d, c.weights, st.crew)
}

// twinPartners maps both rowers of every unspent Seelenzwilling card to each other: a point
// trained on one of them also lands on the other (engine applyTwinTraining).
func twinPartners(rowers []engine.RowerView) map[string]string {
	out := map[string]string{}

	for _, r := range rowers {
		if e := r.Event; e != nil && e.Type == "seelenzwilling" && !e.Spent && e.PartnerID != "" {
			out[r.ID], out[e.PartnerID] = e.PartnerID, r.ID
		}
	}

	return out
}

// training spends points one by one on the best gain, on at most maxRowers rowers; once the
// remaining points are just enough for the missing rowers of minRowers, only new rowers count.
func (b *brain) training(points, minRowers, maxRowers int, kept []engine.TrainingAlloc) []engine.TrainingAlloc {
	plan := &trainingPlan{
		ol: b.outlook(3), twins: twinPartners(b.me.Rowers), alloc: map[trainingKey]int{}, chosen: map[string]bool{},
	}
	minRowers = min(minRowers, len(b.me.Rowers))

	for _, a := range kept {
		for range a.Points {
			plan.place(a.RowerID, a.Stat)
		}
	}

	for plan.spent < points {
		bestV := -1e18
		var bestR string
		var bestS engine.Stat
		mustSpread := minRowers-len(plan.chosen) >= points-plan.spent

		for _, rw := range b.me.Rowers {
			if !trainable(rw.ID, plan.chosen, maxRowers, mustSpread) {
				continue
			}

			for _, s := range engine.TrainableStats {
				v := b.gain(plan.ol, rw.ID, engine.Stats{s: 1})
				if p, ok := plan.twins[rw.ID]; ok {
					v += b.gain(plan.ol, p, engine.Stats{s: 1})
				}

				if v > bestV {
					bestV, bestR, bestS = v, rw.ID, s
				}
			}
		}

		plan.place(bestR, bestS)
	}

	out := make([]engine.TrainingAlloc, 0, len(plan.order))
	for _, k := range plan.order {
		out = append(out, engine.TrainingAlloc{RowerID: k.rower, Stat: k.stat, Points: plan.alloc[k]})
	}

	return out
}

type trainingKey struct {
	rower string
	stat  engine.Stat
}

// trainingPlan is a training decision being built point by point.
type trainingPlan struct {
	ol     *outlook
	twins  map[string]string
	alloc  map[trainingKey]int
	order  []trainingKey // keys of alloc in the order they were first used
	chosen map[string]bool
	spent  int
}

// place spends one point and updates the outlook, so the next point sees its effect.
func (p *trainingPlan) place(rowerID string, stat engine.Stat) {
	key := trainingKey{rowerID, stat}
	if p.alloc[key] == 0 {
		p.order = append(p.order, key)
	}

	p.alloc[key]++
	p.spent++
	p.chosen[rowerID] = true

	for _, st := range p.ol.starts[rowerID] {
		p.ol.add(st, p.ol.comps[st.k].weights[stat])
	}

	if twin, ok := p.twins[rowerID]; ok {
		for _, st := range p.ol.starts[twin] {
			p.ol.add(st, p.ol.comps[st.k].weights[stat])
		}
	}
}

// trainable reports whether a rower may get the next training point: not a new rower once
// maxRowers are chosen, only a new one while the camp team still needs every remaining point.
func trainable(id string, chosen map[string]bool, maxRowers int, mustSpread bool) bool {
	if maxRowers > 0 && len(chosen) >= maxRowers && !chosen[id] {
		return false
	}

	return !mustSpread || !chosen[id]
}

func (b *brain) selection(count int) []string {
	sel := b.d.Rules.Selections[b.d.Calendar[b.view.Current].Selection]

	delta := engine.Stats{}
	for s, v := range sel.Effect {
		delta[engine.Stat(s)] = v
	}

	if sel.Murder != nil {
		delta[engine.StatMotivation] += int(math.Round(sel.Murder.ExpectedMotivation()))
	}

	look := b.outlook(3)
	type cand struct {
		id string
		v  float64
	}

	cs := make([]cand, 0, len(b.me.Rowers))
	for _, r := range b.me.Rowers {
		if len(sel.Ages) > 0 && !slices.Contains(sel.Ages, string(r.Age)) {
			continue
		}

		if mg, _ := sel.MiniGame(); mg != nil {
			exp := mg.ExpectedMotivation(r.Stats[engine.Stat(mg.Chance.Stat)])
			delta = engine.Stats{engine.StatMotivation: int(math.Round(exp))}
		}

		cs = append(cs, cand{r.ID, b.gain(look, r.ID, delta)})
	}

	slices.SortStableFunc(cs, func(a, c cand) int {
		switch {
		case a.v > c.v:
			return -1
		case a.v < c.v:
			return 1
		}

		return 0
	})
	n := min(count, len(cs))

	out := make([]string, n)
	for i := range n {
		out[i] = cs[i].id
	}

	return out
}

// ---------- Tausch ----------

// swap exchanges two stats of the rower if that raises its weighted value over the remaining
// season (nearer competitions count more); otherwise it skips.
func (b *brain) swap(rowerID string) *[2]engine.Stat {
	var rw *engine.RowerView

	for i := range b.me.Rowers {
		if b.me.Rowers[i].ID == rowerID {
			rw = &b.me.Rowers[i]
		}
	}

	if rw == nil {
		return nil
	}

	comps := b.upcoming(len(b.d.Calendar))
	value := func(st engine.Stats) float64 {
		v := 0.0
		for k, c := range comps {
			v += weighted(st, c.weights) / (1 + 0.3*float64(k))
		}

		return v
	}
	base := value(rw.Stats)
	best, bestV := (*[2]engine.Stat)(nil), base+0.5

	for i, s1 := range engine.TrainableStats {
		for _, s2 := range engine.TrainableStats[i+1:] {
			st := engine.Stats{}
			maps.Copy(st, rw.Stats)

			st[s1], st[s2] = st[s2], st[s1]

			v := value(st) * (1 + b.rng.NormFloat64()*b.p.noise()*0.2)
			if v > bestV {
				best, bestV = &[2]engine.Stat{s1, s2}, v
			}
		}
	}

	return best
}

// ---------- draft ----------

// draft picks the card that adds the most expected medal points over the next competitions.
func (b *brain) draft(offer []engine.DraftCard) string {
	comps := b.upcoming(4)

	fields := make([]*field, len(comps))
	for k, c := range comps {
		fields[k] = b.estimateField(c)
	}

	me := teamOf(b.me)
	eval := func(t *team) float64 {
		v := 0.0

		for k, c := range comps {
			pr, pl := b.lineup(t, c, fields[k], "", 0)
			v += lookahead[k] * pr.value(pl)
		}

		return v
	}
	base := eval(me)

	bestID, bestV := offer[0].ID, -1e18
	for _, card := range offer {
		t := &team{id: me.id, rowers: me.rowers, boats: me.boats, trainers: me.trainers}

		switch {
		case card.Rower != nil:
			t.rowers = append(slices.Clone(me.rowers), *card.Rower)
		case card.Boat != nil:
			t.boats = append(slices.Clone(me.boats), *card.Boat)
		case card.Trainer != nil:
			t.trainers = append(slices.Clone(me.trainers), *card.Trainer)
		}

		v := eval(t) - base

		v += b.rng.NormFloat64() * b.p.noise() * 2
		if v > bestV {
			bestID, bestV = card.ID, v
		}
	}

	return bestID
}
