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
