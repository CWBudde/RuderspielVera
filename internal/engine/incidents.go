package engine

import (
	"math"
	"math/rand/v2"

	"ruderspiel/internal/data"
)

// krebsChance is one crew's Krebs probability (‰): the base (rules or Ereignis) scaled up for
// bigger boats and by the reference Technik (TechnikPerSeat) over the crew's weakest Technik
// (a crew is only as clean as its worst rower), clamped to [Min, Max]. This equals the old
// "reference × seats over Technik sum" with the sum replaced by seats × the lowest Technik.
func krebsChance(base, seats, minTechnik int, ks data.KrebsScaling) int {
	ref := float64(ks.TechnikPerSeat)
	v := float64(base) * float64(ks.SeatPercent[seats]) / 100 * ref / float64(max(minTechnik, 1))

	return min(max(int(math.Round(v)), ks.Min), ks.Max)
}

// minTechnik is the lowest Technik (as it counts in scoring) of a crew, 0 for an empty crew.
func minTechnik(rowers []*rower) int {
	if len(rowers) == 0 {
		return 0
	}

	low := rowers[0].stat(StatTechnik)
	for _, r := range rowers[1:] {
		low = min(low, r.stat(StatTechnik))
	}

	return low
}

// rollIncident rolls one d1000 for a water entry. Probabilities are in per mille and the incidents
// are mutually exclusive: 1..kentern = Kentern, the next material values = Materialschaden, the
// next krebs values = Krebs, else none.
func rollIncident(rng *rand.Rand, kentern, material, krebs int) IncidentKind {
	roll := rollD(rng, 1000)
	switch {
	case roll <= kentern:
		return IncidentKentern
	case roll <= kentern+material:
		return IncidentMaterial
	case roll <= kentern+material+krebs:
		return IncidentKrebs
	}

	return IncidentNone
}
