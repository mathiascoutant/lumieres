package api

import (
	"context"
	"html/template"
	"log"
	"net/http"
	"os/exec"

	"lumieres/backend/internal/spotify"
)

// SpotifyCallback is where Spotify sends the browser back after the sign-in.
const SpotifyCallback = "/api/spotify/callback"

// openBrowser is swappable for the tests.
var openBrowser = func(url string) error { return exec.Command("open", url).Run() }

// PlayerStatus is the music playing on the Mac and what follows.
type PlayerStatus struct {
	App      string  `json:"app"`
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Artwork  string  `json:"artwork"`
	Playing  bool    `json:"playing"`
	Position float64 `json:"position"` // seconds, right now
	Duration float64 `json:"duration"`
	// Next is empty when nothing follows or when it is not known.
	Next []spotify.Track `json:"next"`
}

func (s *Server) player() *PlayerStatus {
	np, pos, _, _ := s.playing.Track()
	if np.Title == "" {
		return nil
	}
	if np.Duration > 0 {
		pos = min(pos, np.Duration)
	}
	p := &PlayerStatus{App: np.App, ID: np.ID, Title: np.Title, Artist: np.Artist, Artwork: np.Artwork, Playing: np.Playing,
		Position: pos, Duration: np.Duration, Next: []spotify.Track{}}
	if np.App == "Spotify" {
		p.Next = append(p.Next, s.spotify.Next(context.Background(), np.ID)...)
	}
	return p
}

// linkSpotify opens Spotify's sign-in page on the Mac: that is where it answers.
func (s *Server) linkSpotify(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientID string `json:"clientId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	page, err := s.spotify.Login(body.ClientID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := openBrowser(page); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) unlinkSpotify(w http.ResponseWriter, _ *http.Request) {
	if err := s.spotify.Unlink(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.pushStatus()
	w.WriteHeader(http.StatusNoContent)
}

var callbackPage = template.Must(template.New("").Parse(`<!doctype html><html lang="fr"><meta charset="utf-8"><title>Lumières</title>
<body style="background:#08090C;color:#F7F8FA;font:18px -apple-system,sans-serif;display:grid;place-content:center;height:100vh;margin:0;text-align:center">
<h1 style="margin:0 0 8px">{{if .}}Connexion impossible{{else}}Spotify est relié{{end}}</h1>
<p style="margin:0;color:#B0B6C2">{{if .}}{{.}}{{else}}Tu peux fermer cette page et revenir à l'app.{{end}}</p>`))

func (s *Server) spotifyCallback(w http.ResponseWriter, r *http.Request) {
	message := ""
	if err := s.spotify.Finish(r.Context(), r.URL.Query()); err != nil {
		log.Printf("spotify: %v", err)
		message = err.Error()
	}
	s.pushStatus()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = callbackPage.Execute(w, message)
}
