package engine

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// TestPaintrainOffer checks that only the human player is offered the eights Pizza-Express and
// Paintrain, only in the last draft before the RVB-Endspurt, that taking one uses the pick, and
// that the best own eight then rows the Mixed-Achter.
func TestPaintrainOffer(t *testing.T) {
	t.Parallel()

	g, err := New(threePlayers(5))
	if err != nil {
		t.Fatal(err)
	}

	rng := rand.New(rand.NewPCG(5, 77))
	offered := map[string]int{}

	for steps := 0; !g.Over(); steps++ {
		if steps > 5000 {
			t.Fatal("no game over")
		}

		for _, pid := range g.Pending() {
			dec := autoDecision(g, pid, rng)

			pv := g.CurrentPhase(pid)
			for _, card := range pv.DraftOffer {
				if !card.Personal {
					continue
				}

				want := map[string]int{"paintrain": 12, "pizza-express": 10}
				if pid != "p1" || card.Boat == nil || want[card.Boat.DefID] == 0 || card.Boat.Value != want[card.Boat.DefID] {
					t.Fatalf("unexpected personal card for %s: %+v", pid, card)
				}

				if !g.nextCompetitionRows(Boat8x) {
					t.Errorf("%s offered at station %d, not before the Endspurt", card.Boat.DefID, g.station)
				}

				offered[card.Boat.DefID]++

				if card.Boat.DefID == "paintrain" {
					dec.DraftCardID = card.ID
				}
			}

			if pv.Kind == PhaseRegatta && pid == "p1" {
				for _, r := range pv.Competition.Races {
					if r.Class == Boat8x && r.FixedBoatValue != 12 {
						t.Errorf("p1's eight value %d, want 12 (Paintrain)", r.FixedBoatValue)
					}
				}
			}

			err := g.Submit(pid, dec)
			if err != nil {
				t.Fatalf("phase %s, player %s: %v", g.PhaseID(), pid, err)
			}
		}
	}

	if offered["paintrain"] != 1 || offered["pizza-express"] != 1 {
		t.Fatalf("eights offered %v, want each once", offered)
	}

	if slices.ContainsFunc(g.playerByID("p1").boats, func(b *boat) bool { return b.defID == "pizza-express" }) {
		t.Fatal("p1 got Pizza-Express too: one personal pick must take only one eight")
	}

	if b := g.playerByID("p1").bestBoat(Boat8x); b == nil || b.defID != "paintrain" {
		t.Fatalf("p1's best eight %+v", b)
	}

	final := g.results[len(g.results)-1]
	eights := 0

	for _, rr := range final.Races {
		for _, e := range rr.Entries {
			if e.PlayerID == "" || !strings.HasPrefix(e.BoatID, "kraftwerk-") && !strings.HasPrefix(e.BoatID, "paintrain-") {
				continue
			}

			eights++

			want := 8
			if e.PlayerID == "p1" {
				want = 12
			}

			if e.BoatValue != g.d.Rules.BoatPart(want, 8) {
				t.Errorf("%s: eight boat part %d, want %d", e.PlayerID, e.BoatValue, g.d.Rules.BoatPart(want, 8))
			}
		}
	}

	if eights == 0 {
		t.Error("no eight entry in the final regatta")
	}
}
