package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"lumieres/backend/internal/model"
	"lumieres/backend/internal/soundboard"
)

const maxSoundUpload = 100 << 20

var (
	audioExts = []string{".mp3", ".m4a", ".aac", ".wav", ".aif", ".aiff", ".caf", ".flac"}
	imageExts = []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic"}
)

// Close cuts the sound playing and gives the music back before the server stops.
func (s *Server) Close() {
	s.music.Stop()
	s.tracks.Wait()
	s.sounds.Close()
}

// pressSound plays a shortcut over the music, from its beginning even when it is the
// one playing. Without an id, it cuts the sound.
func (s *Server) pressSound(id string) {
	if id == "" {
		s.sounds.Stop()
		return
	}
	if err := s.playSound(id); err != nil {
		s.hub.broadcastJSON(map[string]string{"type": "error", "message": err.Error()})
	}
}

func (s *Server) playSound(id string) error {
	snd, ok := s.store.Sound(id)
	if !ok {
		return errors.New("ce son n'existe plus")
	}
	path := s.soundFile(snd.File)
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("le fichier audio de « %s » n'est pas sur ce Mac : choisis-le à nouveau", snd.Name)
	}
	s.sounds.Play(soundboard.Sound{ID: snd.ID, Path: path, DurationMs: snd.DurationMs, Volume: snd.Volume})
	return nil
}

// soundFile only ever resolves inside the sounds folder.
func (s *Server) soundFile(name string) string {
	return filepath.Join(s.soundsDir, filepath.Base(name))
}

// saveSound takes a multipart form: "meta" is the sound in JSON, "audio" its file and
// "image" its icon. When updating, a file left out is kept as it is.
func (s *Server) saveSound(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSoundUpload)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			err = errors.New("fichier trop lourd (100 Mo maximum)")
		}
		writeError(w, http.StatusBadRequest, err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	var snd model.Sound
	if err := json.Unmarshal([]byte(r.FormValue("meta")), &snd); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("requête invalide : "+err.Error()))
		return
	}

	// What describes the files is the server's to say, not the app's.
	var old model.Sound
	if id := r.PathValue("id"); id != "" {
		var ok bool
		if old, ok = s.store.Sound(id); !ok {
			writeError(w, http.StatusNotFound, errors.New("ce son n'existe plus"))
			return
		}
	} else {
		old = model.Sound{ID: newID(), CreatedAt: time.Now().UnixMilli()}
	}
	snd.ID, snd.CreatedAt = old.ID, old.CreatedAt
	picked := snd.FileName
	snd.File, snd.FileName, snd.DurationMs = old.File, old.FileName, old.DurationMs
	if snd.Image != "" {
		snd.Image = old.Image
	}

	var added []string
	fail := func(status int, err error) {
		for _, name := range added {
			_ = os.Remove(s.soundFile(name))
		}
		writeError(w, status, err)
	}
	if fh := formFile(r, "audio"); fh != nil {
		name, err := s.keepUpload(fh, snd.ID, audioExts, "format audio non pris en charge : essaie un MP3, un M4A ou un WAV")
		if err != nil {
			fail(http.StatusBadRequest, err)
			return
		}
		added = append(added, name)
		ms, err := soundboard.Length(s.soundFile(name))
		if err != nil {
			fail(http.StatusBadRequest, err)
			return
		}
		// The iPad uploads a copy with a random name; the app gives the real one.
		if picked == "" {
			picked = fh.Filename
		}
		snd.File, snd.FileName, snd.DurationMs = name, picked, ms
	}
	if fh := formFile(r, "image"); fh != nil {
		name, err := s.keepUpload(fh, snd.ID, imageExts, "format d'image non pris en charge : essaie un PNG ou un JPEG")
		if err != nil {
			fail(http.StatusBadRequest, err)
			return
		}
		added = append(added, name)
		snd.Image = name
	}
	if err := snd.Validate(); err != nil {
		fail(http.StatusBadRequest, err)
		return
	}

	s.store.SaveSound(snd)
	s.dropFiles(old, snd)
	s.hub.broadcastJSON(map[string]any{"type": "sounds", "upsert": []model.Sound{snd}})
	writeJSON(w, http.StatusOK, snd)
}

func (s *Server) deleteSound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old, _ := s.store.Sound(id)
	if err := s.store.DeleteSound(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if cur := s.sounds.Status(); cur != nil && cur.ID == id {
		s.sounds.Stop()
	}
	s.dropFiles(old, model.Sound{})
	s.hub.broadcastJSON(map[string]any{"type": "sounds", "delete": []string{id}})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) soundImage(w http.ResponseWriter, r *http.Request) {
	snd, ok := s.store.Sound(r.PathValue("id"))
	if !ok || snd.Image == "" {
		writeError(w, http.StatusNotFound, errors.New("image introuvable"))
		return
	}
	// The app puts the file name in the address: a new image is a new address.
	w.Header().Set("Cache-Control", "max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, s.soundFile(snd.Image))
}

func formFile(r *http.Request, field string) *multipart.FileHeader {
	if files := r.MultipartForm.File[field]; len(files) > 0 {
		return files[0]
	}
	return nil
}

// keepUpload copies an uploaded file into the sounds folder under a name of its own.
func (s *Server) keepUpload(fh *multipart.FileHeader, id string, exts []string, refusal string) (string, error) {
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if !slices.Contains(exts, ext) {
		return "", errors.New(refusal)
	}
	src, err := fh.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	if err := os.MkdirAll(s.soundsDir, 0o755); err != nil {
		return "", err
	}
	name := id + "-" + newID() + ext
	dst, err := os.Create(s.soundFile(name))
	if err != nil {
		return "", err
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(s.soundFile(name))
		return "", err
	}
	return name, nil
}

// dropFiles deletes the files of old that the sound no longer uses.
func (s *Server) dropFiles(old, now model.Sound) {
	if old.File != "" && old.File != now.File {
		_ = os.Remove(s.soundFile(old.File))
	}
	if old.Image != "" && old.Image != now.Image {
		_ = os.Remove(s.soundFile(old.Image))
	}
}
