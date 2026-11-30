package data

import "testing"

func TestAnonymize(t *testing.T) {
	t.Parallel()

	if publicBuild {
		t.Skip("parse already anonymized the names")
	}

	d, err := parse()
	if err != nil {
		t.Fatal(err)
	}

	realNames := map[string]bool{}
	count := map[string]int{}

	for _, r := range d.Rowers {
		realNames[r.Name] = true
		count[r.Gender]++
	}

	for _, tr := range d.Trainers {
		realNames[tr.Name] = true
		count[tr.Gender]++
	}

	for gender, n := range count {
		if len(publicNames[gender]) < n {
			t.Errorf("publicNames[%q] has %d names, need %d", gender, len(publicNames[gender]), n)
		}
	}

	anonymize(d)

	seen := map[string]bool{}
	check := func(id, name string) {
		if realNames[name] {
			t.Errorf("%s: public name %q is a real name", id, name)
		}

		if seen[name] {
			t.Errorf("%s: public name %q is used twice", id, name)
		}

		seen[name] = true
	}

	for _, r := range d.Rowers {
		check(r.ID, r.Name)
	}

	for _, tr := range d.Trainers {
		check(tr.ID, tr.Name)
	}
}
