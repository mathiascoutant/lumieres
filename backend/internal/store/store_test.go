package store

import (
	"path/filepath"
	"testing"

	"lumieres/backend/config"
	"lumieres/backend/internal/model"
)

func TestANewComputerStartsWithTheShippedShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "show.json")
	s := Open("", "", path, config.Show)
	fixtures := s.Fixtures()
	if len(fixtures) == 0 || len(s.Scenes()) == 0 {
		t.Fatalf("%d appareils, %d scènes", len(fixtures), len(s.Scenes()))
	}
	for _, f := range fixtures {
		if err := f.Validate(); err != nil {
			t.Errorf("%s : %v", f.Name, err)
		}
	}
	// The next start reads the local copy, with the changes made since.
	if _, err := s.DeleteFixture(fixtures[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := len(Open("", "", path, config.Show).Fixtures()); got != len(fixtures)-1 {
		t.Errorf("%d appareils après redémarrage, attendu %d", got, len(fixtures)-1)
	}
}

func TestTheShippedShowNeverReplacesAnExistingOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "show.json")
	s := Open("", "", path, nil)
	s.SaveFixture(model.Fixture{ID: "a", Name: "à moi"})
	if got := Open("", "", path, config.Show).Fixtures(); len(got) != 1 || got[0].ID != "a" {
		t.Errorf("appareils remplacés : %d", len(got))
	}
}
