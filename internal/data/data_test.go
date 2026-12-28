package data

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Parallel()

	d, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(d.Rowers) != 61 {
		t.Errorf("rowers = %d, want 61", len(d.Rowers))
	}

	if len(d.Calendar) != 53 {
		t.Errorf("stations = %d, want 53", len(d.Calendar))
	}

	if len(d.Trainers) != 10 {
		t.Errorf("trainers = %d, want 10", len(d.Trainers))
	}

	if len(d.Events) < 12 {
		t.Errorf("event types = %d, want at least 12", len(d.Events))
	}
}

func TestRowers(t *testing.T) {
	t.Parallel()

	d := MustLoad()
	ids := map[string]bool{}
	perAge := map[string]int{}

	for _, rw := range d.Rowers {
		if ids[rw.ID] {
			t.Errorf("duplicate id %s", rw.ID)
		}

		ids[rw.ID] = true
		perAge[rw.Age]++
		sum := 0

		for _, s := range StatNames {
			if rw.Stats[s] < 5 {
				t.Errorf("%s: %s = %d < 5", rw.ID, s, rw.Stats[s])
			}

			sum += rw.Stats[s]
		}

		if sum != rw.Rank {
			t.Errorf("%s: sum %d != rank %d", rw.ID, sum, rw.Rank)
		}

		if want := "rower-" + rw.Age + "-" + rw.Gender; rw.ArtKey != want {
			t.Errorf("%s: artKey %q, want %q", rw.ID, rw.ArtKey, want)
		}
	}

	if perAge["kinder"] != 14 || perAge["b"] != 30 || perAge["a"] != 17 {
		t.Errorf("age split = %v, want kinder 14, b 30, a 17", perAge)
	}

	for _, id := range []string{"michel-a", "matilda-a", "matilda-a-2", "lea-b", "lea-a", "johanna-kinder", "johanna-a"} {
		if !ids[id] {
			t.Errorf("missing id %s", id)
		}
	}

	if d.Rowers[0].ID != "michel-a" || d.Rowers[0].Rank != 100 {
		t.Errorf("Michel must be rank 100, top is %s (%d)", d.Rowers[0].ID, d.Rowers[0].Rank)
	}
}

func TestCompetitionStations(t *testing.T) {
	t.Parallel()

	d := MustLoad()
	for _, s := range d.Calendar {
		switch s.Type {
		case "regatta", "ergocup", "jtfo":
			c := d.Competitions[s.Competition]
			if c == nil {
				t.Fatalf("station %s has no competition", s.ID)
			}

			for n := MinPlayers; n <= MaxPlayers; n++ {
				if len(d.RacesFor(c, n)) == 0 {
					t.Errorf("%s: no races for %d players", s.ID, n)
				}
			}
		}
	}
	// Every race fillable is covered by Validate; check it runs on a broken copy too.
	c := *d.Competitions["bremen"]
	r := c.Races[0]
	r.Ages = []string{"kinder"}
	r.Genders = []string{"m"}
	r.Class, r.Seats = "8x", 8

	err := d.checkRace(&c, r)
	if err == nil || !strings.Contains(err.Error(), "not fillable") {
		t.Errorf("expected not fillable, got %v", err)
	}
}

// TestErgoRaces checks that only the last Ergo-Cup has fours (next to its singles) and that ergo
// races have no other crew size.
func TestErgoRaces(t *testing.T) {
	t.Parallel()

	d := MustLoad()
	want := map[string]map[int]int{"mindoor": {1: 6}, "drc": {1: 6}, "osnabrueck": {1: 6, 4: 6}}

	for id, seats := range want {
		got := map[int]int{}
		for _, r := range d.Competitions[id].Races {
			got[r.Seats]++
		}

		if !maps.Equal(got, seats) {
			t.Errorf("%s: races by seats %v, want %v", id, got, seats)
		}
	}

	c := d.Competitions["osnabrueck"]
	race := c.Races[0]
	race.Seats = 2

	err := checkRaceSpec(c, race)
	if err == nil {
		t.Error("ergo race with 2 seats accepted")
	}
}

func TestStationTypes(t *testing.T) {
	t.Parallel()

	d := MustLoad()
	want := map[string]string{
		"s5-hankensbuettel": "camp", "s6-kassel-camp": "camp", "s3-wr5": "selection",
		"s5-basketball": "selection", "s8-wanderfahrt": "selection", "s2-mindoor": "ergocup",
		"s3-drc": "ergocup", "s4-osnabrueck": "ergocup", "s10-jtfo": "jtfo", "s1-hildesheim": "regatta",
		"s11-rvh": "regatta", "s12-rvb": "regatta",
	}
	got := map[string]string{}
	count := map[string]int{}

	for _, s := range d.Calendar {
		got[s.ID] = s.Type
		count[s.Type]++
	}

	for id, typ := range want {
		if got[id] != typ {
			t.Errorf("%s: type %q, want %q", id, got[id], typ)
		}
	}

	if count["event"] != 11 || count["ereignis"] != 11 || count["training"] != 12 {
		t.Errorf("counts = %v", count)
	}
}

func TestValidateIncidentsAndMotivation(t *testing.T) {
	t.Parallel()

	d, err := parse()
	if err != nil {
		t.Fatal(err)
	}

	d.Rules.Incidents.KenternBySeats = map[int]int{1: 20, 2: 10, 4: 5, 3: 1}
	d.Rules.Incidents.Material = 990 // + Krebs max 10 + Kentern 20 > 1000 ‰
	d.Rules.Incidents.KrebsScaling = KrebsScaling{SeatPercent: map[int]int{1: 100, 2: 100, 4: 100}, Min: 50, Max: 10}
	d.Competitions["jtfo"].Weights = map[string]float64{"technik": 1}

	err = d.Validate()
	if err == nil {
		t.Fatal("broken data accepted")
	}

	for _, want := range []string{
		"kenternBySeats needs a value >= 0 for 8 seats",
		"unknown boat size 3",
		"exceed 1000 ‰",
		"technikPerSeat must be > 0",
		"0 <= min <= max",
		"seatPercent needs a value > 0 for 8 seats",
		"competition jtfo: Motivation must count",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing problem %q in:\n%v", want, err)
		}
	}
}

func TestHoopsOdds(t *testing.T) {
	t.Parallel()

	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	h := d.Rules.Selections["basketball"].Hoops
	if h.Tries() != 3 {
		t.Errorf("%d throws, want 3", h.Tries())
	}

	for technik := range 60 {
		c, next := h.SuccessChance(technik), h.SuccessChance(technik+1)
		if c < h.Chance.Min || c > h.Chance.Max || next < c {
			t.Errorf("Technik %d: chance %d, next %d", technik, c, next)
		}

		e := h.ExpectedMotivation(technik)
		if e < 2 || e > 10 || h.ExpectedMotivation(technik+1) < e {
			t.Errorf("Technik %d: expected Motivation %.2f", technik, e)
		}
	}

	// 1/8, 3/8, 3/8, 1/8 of 2, 5, 8, 10.
	even := &MiniGame{Motivation: []int{2, 5, 8, 10}}
	even.Chance.Min, even.Chance.Max = 50, 50

	if e := even.ExpectedMotivation(0); e != 6.375 {
		t.Errorf("expected Motivation at 50 %%: %v, want 6.375", e)
	}
}

func TestValidateHoops(t *testing.T) {
	t.Parallel()

	d, err := parse()
	if err != nil {
		t.Fatal(err)
	}

	bad := &MiniGame{Motivation: []int{0, 5, 3}}
	bad.Chance.Min, bad.Chance.Max = 90, 120
	d.Rules.Selections["basketball"] = Selection{Count: 5, Hoops: bad}
	d.Rules.Selections["wr5"] = Selection{Count: 5, Hoops: bad, Effect: map[string]int{"motivation": 10}}
	d.Rules.Selections["wanderfahrt"] = Selection{Count: 5, Hoops: bad, Ergo: bad}

	err = d.Validate()
	if err == nil {
		t.Fatal("broken hoops accepted")
	}

	for _, want := range []string{
		"positive, non-decreasing motivation",
		"0 <= min <= max <= 100",
		`bad selection "wr5"`,
		`bad selection "wanderfahrt"`,
		"chance needs a stat",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing problem %q in:\n%v", want, err)
		}
	}
}

func TestValidateDrawabilityAndRefs(t *testing.T) {
	t.Parallel()

	d, err := parse()
	if err != nil {
		t.Fatal(err)
	}

	// Only conditional or scoped event cards left: nothing is drawable in every situation.
	for i := range d.Events {
		if d.Events[i].Type != "mission" && d.Events[i].Type != "seelenzwilling" {
			d.Events[i].Scope = ScopeWater
		}
	}

	for i := range d.Ereignisse {
		if d.Ereignisse[i].Effect == EffTrainingPoints {
			d.Ereignisse[i].Value = 0

			break
		}
	}

	d.Rules.Selections["wr5"] = Selection{Count: 5, Effect: map[string]int{"magie": 3}}
	d.Missions[0].Condition.Class = "3x"
	d.Missions[0].Condition.Kind = "marathon"

	err = d.Validate()
	if err == nil {
		t.Fatal("broken data accepted")
	}

	for _, want := range []string{
		"events: need a card with scope any and no context",
		"training_points value must be > 0",
		`selection "wr5" has bad effect stat "magie"`,
		`bad class "3x"`,
		`bad kind "marathon"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing problem %q in:\n%v", want, err)
		}
	}
}

// TestRaceCox checks the cox modes: Kinder fours and the eight require a cox, other water fours
// allow one, and no other race has one.
func TestRaceCox(t *testing.T) {
	t.Parallel()

	d := MustLoad()

	for id, c := range d.Competitions {
		races := slices.Clone(c.Races)
		for _, v := range c.Variants {
			races = append(races, v...)
		}

		for _, r := range races {
			want := ""

			switch {
			case !c.Water || (r.Class != "4x" && r.Class != "8x"):
			case r.Class == "8x" || slices.Equal(r.Ages, []string{"kinder"}):
				want = CoxRequired
			default:
				want = CoxOptional
			}

			if r.Cox != want {
				t.Errorf("%s/%s: cox %q, want %q", id, r.ID, r.Cox, want)
			}
		}
	}

	bremen := d.Competitions["bremen"]
	cases := []struct {
		raceID, cox string
	}{
		{"2x-a-w", CoxOptional}, // no cox in a double
		{"4x-kinder-w", ""},     // Kinder four without a cox
		{"4x-kinder-w", CoxOptional},
		{"4x-a-w", "sometimes"},
	}

	for _, tc := range cases {
		i := slices.IndexFunc(bremen.Races, func(r Race) bool { return r.ID == tc.raceID })
		race := bremen.Races[i]
		race.Cox = tc.cox

		if checkRaceSpec(bremen, race) == nil {
			t.Errorf("%s with cox %q accepted", tc.raceID, tc.cox)
		}
	}
}
