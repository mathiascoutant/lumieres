// Package nowplaying asks Spotify on the Mac which track is playing, and looks its
// genre and tempo up in public music databases (iTunes, Deezer), without any
// account.
package nowplaying

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"lumieres/backend/internal/model"
)

// script asks Spotify, then Apple Music, without launching them: app, title,
// artist, album, state, position (s), duration (ms), id, cover.
const script = `set out to ""
if application "Spotify" is running then
	tell application "Spotify"
		if player state is not stopped then set out to "Spotify" & tab & (name of current track) & tab & (artist of current track) & tab & (album of current track) & tab & (player state as string) & tab & (player position as string) & tab & ((duration of current track) as string) & tab & (id of current track) & tab & (artwork url of current track)
	end tell
end if
if out is "" and application "Music" is running then
	tell application "Music"
		if player state is playing then set out to "Musique" & tab & (name of current track) & tab & (artist of current track) & tab & (album of current track) & tab & "playing" & tab & (player position as string) & tab & ((duration of current track) * 1000 as string) & tab & (persistent ID of current track)
	end tell
end if
return out`

// Info is what the databases say about a track.
type Info struct {
	Genres []string
	BPM    float64
	Lines  []model.LyricLine
}

// Watcher polls the player while it is active.
type Watcher struct {
	mu      sync.Mutex
	active  bool // the automatic show runs: the genre and lyrics are needed too
	watched func() bool
	cur     model.NowPlaying
	cache   map[string]Info
	pending string
	posAt   time.Time // when cur.Position was read
	reading func(np model.NowPlaying, at time.Time)

	// Swappable for the tests.
	ask    func(ctx context.Context) (string, error)
	lookup func(ctx context.Context, np model.NowPlaying) Info
}

func New() *Watcher {
	w := &Watcher{cache: map[string]Info{}}
	w.ask = askPlayer
	client := &http.Client{Timeout: 6 * time.Second}
	w.lookup = func(ctx context.Context, np model.NowPlaying) Info { return lookupOnline(ctx, client, np) }
	return w
}

// Watch keeps following the player while watched says someone looks at it, even
// without the automatic show.
func (w *Watcher) Watch(watched func() bool) { w.watched = watched }

// OnReading hands over each raw answer of the player and the moment it describes. Set
// it before Run.
func (w *Watcher) OnReading(f func(np model.NowPlaying, at time.Time)) { w.reading = f }

// SetActive says whether the automatic show needs the track.
func (w *Watcher) SetActive(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.active = on
}

// Now returns the track playing, empty when none.
func (w *Watcher) Now() model.NowPlaying {
	w.mu.Lock()
	defer w.mu.Unlock()
	np := w.cur
	np.Genres = append([]string(nil), np.Genres...)
	return np
}

// idleEvery spaces the readings when only a screen follows them.
const idleEvery = 2

// Run polls the player until ctx ends.
func (w *Watcher) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.mu.Lock()
			active := w.active
			w.mu.Unlock()
			switch {
			case active, w.watched != nil && w.watched() && n%idleEvery == 0:
				w.Poll(ctx)
			case w.watched == nil || !w.watched():
				w.mu.Lock()
				w.cur = model.NowPlaying{}
				w.mu.Unlock()
			}
		}
	}
}

// Poll asks the player once and starts the lookup of a new track.
func (w *Watcher) Poll(ctx context.Context) {
	actx, cancel := context.WithTimeout(ctx, 3*time.Second)
	start := time.Now()
	out, err := w.ask(actx)
	readAt := start.Add(time.Since(start) / 2) // the player answered halfway through
	cancel()
	if err != nil {
		return // Spotify busy or permission pending: try again later
	}
	parts := strings.Split(strings.TrimSpace(out), "\t")
	var raw model.NowPlaying
	if w.reading != nil {
		defer func() { w.reading(raw, readAt) }() // once unlocked
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(parts) < 5 || parts[1] == "" {
		w.cur = model.NowPlaying{}
		return
	}
	np := model.NowPlaying{App: parts[0], Title: parts[1], Artist: parts[2], Album: parts[3], Playing: parts[4] == "playing"}
	if len(parts) >= 8 {
		np.Position = number(parts[5])
		np.Duration = number(parts[6]) / 1000
		np.ID = parts[7]
	}
	if len(parts) >= 9 && strings.HasPrefix(parts[8], "https://") {
		np.Artwork = parts[8]
	}
	raw = np
	key := strings.ToLower(np.Artist + "\x00" + np.Title)
	if info, ok := w.cache[key]; ok {
		np.Genres, np.BPM, np.Lyrics = info.Genres, info.BPM, len(info.Lines) > 0
	} else if w.active { // nothing is asked online for a mere display
		np.Looking = true
		if w.pending != key {
			w.pending = key
			go w.find(ctx, key, np)
		}
	}
	// Each reading is off by a few hundredths of a second (the time osascript
	// takes): while the same track plays on without a jump, the readings are
	// blended into the clock already running rather than taken as they come.
	if np.Playing && w.cur.Playing && np.ID == w.cur.ID && np.Title == w.cur.Title {
		expected := w.cur.Position + readAt.Sub(w.posAt).Seconds()
		if d := np.Position - expected; math.Abs(d) < 0.15 {
			np.Position = expected + 0.2*d
		}
	}
	w.cur, w.posAt = np, readAt
}

// number reads "92,554" as well as "92.554": AppleScript writes numbers the way
// the Mac's language does.
func number(s string) float64 {
	v, _ := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
	return v
}

// Track returns the track playing, where it is right now (seconds) and its
// dated lyrics. ok is false when nothing plays.
func (w *Watcher) Track() (np model.NowPlaying, pos float64, lines []model.LyricLine, ok bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	np = w.cur
	if np.Title == "" {
		return np, 0, nil, false
	}
	pos = np.Position
	if np.Playing {
		pos += time.Since(w.posAt).Seconds()
	}
	key := strings.ToLower(np.Artist + "\x00" + np.Title)
	return np, pos, w.cache[key].Lines, np.Playing
}

func (w *Watcher) find(ctx context.Context, key string, np model.NowPlaying) {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	info := w.lookup(lctx, np)
	log.Printf("morceau : %s — %s : %v, %.0f BPM, %d lignes de paroles datées", np.Artist, np.Title, info.Genres, info.BPM, len(info.Lines))
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cache[key] = info // also when nothing was found: do not ask again for this track
	w.pending = ""
	if strings.ToLower(w.cur.Artist+"\x00"+w.cur.Title) == key {
		w.cur.Genres, w.cur.BPM, w.cur.Lyrics, w.cur.Looking = info.Genres, info.BPM, len(info.Lines) > 0, false
	}
}

func askPlayer(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).Output()
	return string(out), err
}

// lookupOnline asks iTunes, Deezer and LRCLIB at the same time.
func lookupOnline(ctx context.Context, client *http.Client, np model.NowPlaying) Info {
	title, artist := np.Title, np.Artist
	var info Info
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		lines := lyrics(ctx, client, np)
		mu.Lock()
		info.Lines = lines
		mu.Unlock()
	}()
	go func() {
		defer wg.Done()
		if g := itunesGenre(ctx, client, title, artist); g != "" {
			mu.Lock()
			info.Genres = append(info.Genres, g)
			mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		genres, bpm := deezer(ctx, client, title, artist)
		mu.Lock()
		info.Genres = append(info.Genres, genres...)
		info.BPM = bpm
		mu.Unlock()
	}()
	wg.Wait()
	return info
}

var (
	extraTitle = regexp.MustCompile(`(?i)\s*(\(.*?\)|\[.*?\]|\s-\s.*$)`)
	moreArtist = regexp.MustCompile(`(?i)\s*(,|&|\bfeat\.?|\bft\.?|\bx\b|\bet\b).*$`)
)

// cleanTitle drops "(Remastered)", "- Radio Edit"… which the databases spell differently.
func cleanTitle(t string) string {
	if c := strings.TrimSpace(extraTitle.ReplaceAllString(t, "")); c != "" {
		return c
	}
	return t
}

func mainArtist(a string) string {
	if c := strings.TrimSpace(moreArtist.ReplaceAllString(a, "")); c != "" {
		return c
	}
	return a
}

func itunesGenre(ctx context.Context, client *http.Client, title, artist string) string {
	q := url.Values{"term": {mainArtist(artist) + " " + cleanTitle(title)}, "entity": {"song"}, "limit": {"5"}, "country": {"FR"}}
	var res struct {
		Results []struct {
			ArtistName       string `json:"artistName"`
			PrimaryGenreName string `json:"primaryGenreName"`
		} `json:"results"`
	}
	if err := getJSON(ctx, client, "https://itunes.apple.com/search?"+q.Encode(), &res); err != nil || len(res.Results) == 0 {
		return ""
	}
	want := strings.ToLower(mainArtist(artist))
	for _, r := range res.Results {
		if strings.Contains(strings.ToLower(r.ArtistName), want) {
			return r.PrimaryGenreName
		}
	}
	return "" // another artist's song: its genre says nothing about this one
}

func deezer(ctx context.Context, client *http.Client, title, artist string) ([]string, float64) {
	var found struct {
		Data []struct {
			ID     int64 `json:"id"`
			Artist struct {
				Name string `json:"name"`
			} `json:"artist"`
			Album struct {
				ID int64 `json:"id"`
			} `json:"album"`
		} `json:"data"`
	}
	strict := fmt.Sprintf(`artist:"%s" track:"%s"`, mainArtist(artist), cleanTitle(title))
	for _, q := range []string{strict, mainArtist(artist) + " " + cleanTitle(title)} {
		u := "https://api.deezer.com/search?" + url.Values{"q": {q}, "limit": {"3"}}.Encode()
		if err := getJSON(ctx, client, u, &found); err == nil && len(found.Data) > 0 {
			break
		}
	}
	want := strings.ToLower(mainArtist(artist))
	for _, t := range found.Data {
		if !strings.Contains(strings.ToLower(t.Artist.Name), want) {
			continue
		}
		var album struct {
			Genres struct {
				Data []struct {
					Name string `json:"name"`
				} `json:"data"`
			} `json:"genres"`
		}
		var track struct {
			BPM float64 `json:"bpm"`
		}
		var genres []string
		if getJSON(ctx, client, fmt.Sprintf("https://api.deezer.com/album/%d", t.Album.ID), &album) == nil {
			for _, g := range album.Genres.Data {
				genres = append(genres, g.Name)
			}
		}
		_ = getJSON(ctx, client, fmt.Sprintf("https://api.deezer.com/track/%d", t.ID), &track)
		return genres, track.BPM
	}
	return nil, 0
}

func getJSON(ctx context.Context, client *http.Client, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Lumieres/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s : %s", u, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// lyrics fetches the time-synced lyrics of the track from LRCLIB, a free and open
// database. Only the timing of the lines and their repetitions are used.
func lyrics(ctx context.Context, client *http.Client, np model.NowPlaying) []model.LyricLine {
	type entry struct {
		TrackName    string  `json:"trackName"`
		ArtistName   string  `json:"artistName"`
		Duration     float64 `json:"duration"`
		SyncedLyrics string  `json:"syncedLyrics"`
	}
	var found []entry
	q := url.Values{"track_name": {cleanTitle(np.Title)}, "artist_name": {mainArtist(np.Artist)}}
	if err := getJSON(ctx, client, "https://lrclib.net/api/search?"+q.Encode(), &found); err != nil {
		return nil
	}
	// The same song is often listed several times: take the one of the same length.
	best, bestDiff := -1, 1e9
	for i, e := range found {
		if e.SyncedLyrics == "" {
			continue
		}
		diff := 0.0
		if np.Duration > 0 {
			diff = math.Abs(e.Duration - np.Duration)
		}
		if diff < bestDiff {
			best, bestDiff = i, diff
		}
	}
	if best < 0 || bestDiff > 4 { // another version (radio edit, extended…): its timing would mislead
		return nil
	}
	return parseLRC(found[best].SyncedLyrics)
}

var lrcTime = regexp.MustCompile(`^\[(\d+):(\d+(?:[.:]\d+)?)\](.*)$`)

func parseLRC(text string) []model.LyricLine {
	var lines []model.LyricLine
	for _, raw := range strings.Split(text, "\n") {
		m := lrcTime.FindStringSubmatch(strings.TrimSpace(raw))
		if m == nil {
			continue
		}
		min, _ := strconv.ParseFloat(m[1], 64)
		sec, _ := strconv.ParseFloat(strings.Replace(m[2], ":", ".", 1), 64)
		lines = append(lines, model.LyricLine{T: min*60 + sec, Text: strings.TrimSpace(m[3])})
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].T < lines[j].T })
	return lines
}
