// Package config holds the show shipped with the project: fixtures, scenes, stage,
// settings and sounds. A computer that has none yet starts from it.
package config

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"lumieres/backend/internal/model"
)

// Show is a copy of data/show.json.
//
//go:embed show.json
var Show []byte

// The files of the sound board, copied from data/sounds.
//
//go:embed sounds
var sounds embed.FS

// InstallSounds writes to dir the shipped files that the sound board needs and that
// are missing there. Files already present are left alone.
func InstallSounds(dir string, board []model.Sound) (installed int, err error) {
	for _, snd := range board {
		if snd.File == "" {
			continue
		}
		name := filepath.Base(snd.File)
		dst := filepath.Join(dir, name)
		if _, statErr := os.Stat(dst); statErr == nil {
			continue
		}
		raw, readErr := sounds.ReadFile(path.Join("sounds", name))
		if errors.Is(readErr, fs.ErrNotExist) {
			continue // a sound added on another computer, not shipped
		}
		if readErr != nil {
			return installed, readErr
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return installed, err
		}
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			return installed, err
		}
		installed++
	}
	return installed, nil
}
