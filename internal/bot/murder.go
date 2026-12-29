package bot

import (
	"slices"

	"ruderspiel/internal/engine"
)

// ---------- Mörderspiel (Wanderfahrt) ----------

// showClipPercent is how often a bot murderer shows the clothes peg on a day.
const showClipPercent = 90

// guessPercent is how often the personality accuses somebody at random instead of thinking.
func (p Personality) guessPercent() int {
	if p == Taktiker {
		return 0
	}

	return 25
}

// murder decides the phases of the Mörderspiel.
func (b *brain) murder(pv engine.PhaseView, dec *engine.Decision) {
	switch pv.Kind {
	case engine.PhaseMurderDay:
		dec.Places, dec.ShowClip = b.murderDay(pv.Murder)
		dec.ShowClip = dec.ShowClip && b.view.Mode != engine.ModeMord // a phase of its own there
	case engine.PhaseMurderClip:
		dec.ClipIDs = b.murderClip(pv.Murder)
	case engine.PhaseMurderVote:
		dec.AccusedID = b.murderVote(pv.Murder)
	}
}

// murderDay sends every living own rower to a random place; a murderer usually shows the peg.
func (b *brain) murderDay(m *engine.MurderView) ([]engine.MurderPlace, bool) {
	var out []engine.MurderPlace

	murderer := false

	for _, p := range m.People {
		if p.PlayerID == b.pid && p.Out == "" {
			murderer = murderer || slices.Contains(m.MurdererIDs, p.RowerID)
			out = append(out, engine.MurderPlace{RowerID: p.RowerID, Place: m.Places[b.rng.IntN(len(m.Places))]})
		}
	}

	return out, murderer && b.rng.IntN(100) < showClipPercent
}

// murderClip picks who sees the clothes peg: rivals first, as many as allowed. A murderer with only
// one other rower around would give themselves away and waits. Without a murderer the choice does
// nothing, so the same thinking is fine.
func (b *brain) murderClip(m *engine.MurderView) []string {
	clip := m.Clip
	if len(clip.Candidates) < 2 || b.rng.IntN(100) >= showClipPercent {
		return nil
	}

	var rivals, own []string

	for _, id := range clip.Candidates {
		i := slices.IndexFunc(m.People, func(p engine.MurderPerson) bool { return p.RowerID == id })
		if m.People[i].PlayerID == b.pid {
			own = append(own, id)
		} else {
			rivals = append(rivals, id)
		}
	}

	b.rng.Shuffle(len(rivals), func(i, j int) { rivals[i], rivals[j] = rivals[j], rivals[i] })

	picks := slices.Concat(rivals, own)

	// Leave at least one other suspect at the place.
	return picks[:min(clip.Max, len(clip.Candidates)-1)]
}

// murderVote accuses one of the living rivals who were most often where somebody saw the peg.
// A player whose rowers are all innocent knows that; the murderer's owner accuses a rival too,
// which looks the same to the others.
func (b *brain) murderVote(murder *engine.MurderView) string {
	var suspects, others []string

	best := -1
	guess := b.rng.IntN(100) < b.p.guessPercent()

	for _, person := range murder.People {
		switch {
		case person.Out != "" || slices.Contains(murder.MurdererIDs, person.RowerID):
			continue
		case person.PlayerID == b.pid:
			others = append(others, person.RowerID)
			continue
		}

		n := 0
		if !guess {
			n = timesNearVictim(murder, person.RowerID)
		}

		if n > best {
			best, suspects = n, nil
		}

		if n == best {
			suspects = append(suspects, person.RowerID)
		}
	}

	if len(suspects) == 0 { // no rival left
		suspects = others
	}

	return suspects[b.rng.IntN(len(suspects))]
}

// timesNearVictim counts the days the rower was at the place where somebody saw the peg.
func timesNearVictim(m *engine.MurderView, rowerID string) int {
	n := 0

	for _, d := range m.History {
		for _, id := range d.VictimIDs {
			if id != rowerID && placeOf(d, rowerID) == placeOf(d, id) {
				n++
			}
		}
	}

	return n
}

func placeOf(d engine.MurderDay, rowerID string) string {
	i := slices.IndexFunc(d.Places, func(p engine.MurderPlace) bool { return p.RowerID == rowerID })
	if i < 0 {
		return ""
	}

	return d.Places[i].Place
}
