package data

// Invented first names for public builds (GitHub Pages), per gender. None of them is the name of
// a rower or trainer in rowers.json or trainers.json, so every card gets a unique name. Each list
// must hold at least as many names as there are rowers plus trainers of that gender.
var publicNames = map[string][]string{
	"m": {
		"Felix", "Leon", "Finn", "Elias", "Ben", "Henri", "Emil", "Theo", "Moritz", "Linus",
		"Oskar", "Till", "Mats", "Ole", "Bastian", "Carl", "David", "Erik", "Florian", "Gustav",
		"Hugo", "Ilias", "Karl", "Lars", "Leo", "Nick", "Philipp", "Rafael", "Samuel", "Timo",
		"Valentin", "Vincent", "Jannik", "Konstantin", "Levi", "Milan", "Benedikt", "Torben",
	},
	"w": {
		"Emma", "Lina", "Marie", "Charlotte", "Frieda", "Greta", "Luisa", "Maja", "Nora", "Paula",
		"Romy", "Rosa", "Thea", "Wilma", "Zoe", "Amelie", "Antonia", "Carla", "Eva", "Finja",
		"Helene", "Isabel", "Jule", "Katharina", "Magdalena", "Merle", "Ronja", "Sarah", "Svenja",
		"Alma", "Berit", "Fenja", "Hedda", "Inga", "Liv", "Smilla", "Judith", "Anouk",
	},
}

// anonymize replaces the names of all rowers and trainers with invented, unique first names. The
// assignment is fixed (same name for the same card in every game), so replays stay stable.
func anonymize(d *Data) {
	next := map[string]int{}
	pick := func(gender string) string {
		names := publicNames[gender]
		if len(names) == 0 {
			names = publicNames["w"]
		}

		i := next[gender]
		next[gender]++

		return names[i%len(names)]
	}

	for i := range d.Rowers {
		d.Rowers[i].Name = pick(d.Rowers[i].Gender)
	}

	for i := range d.Trainers {
		d.Trainers[i].Name = pick(d.Trainers[i].Gender)
	}
}
