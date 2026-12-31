package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"lumieres/backend/internal/model"
)

func TestEverySoundOfTheShippedShowIsInstalledOnce(t *testing.T) {
	var show struct {
		Sounds map[string]model.Sound `json:"sounds"`
	}
	if err := json.Unmarshal(Show, &show); err != nil {
		t.Fatal(err)
	}
	board := []model.Sound{{ID: "x", File: "absent.mp3"}} // not shipped: ignored
	for _, snd := range show.Sounds {
		board = append(board, snd)
	}
	dir := filepath.Join(t.TempDir(), "sounds")
	if n, err := InstallSounds(dir, board); err != nil || n != len(show.Sounds) {
		t.Fatalf("%d sons installés sur %d : %v", n, len(show.Sounds), err)
	}
	mine := filepath.Join(dir, board[1].File)
	if err := os.WriteFile(mine, []byte("à moi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := InstallSounds(dir, board); err != nil || n != 0 {
		t.Errorf("%d sons réinstallés : %v", n, err)
	}
	if raw, _ := os.ReadFile(mine); string(raw) != "à moi" {
		t.Error("fichier existant remplacé")
	}
}
