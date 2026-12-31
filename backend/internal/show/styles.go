// Package show composes a light show live from the music: the style of the track
// picks the colours and the character of the effects, the tempo and the part of
// the track drive them.
package show

import (
	"math"
	"strings"
	"time"

	"lumieres/backend/internal/model"
)

// Color is a named colour of the palette, as RGBWAU levels for the LED fixtures.
type Color struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Hex  string `json:"hex"`
	rgb  [6]float64
}

// Colors is the palette the ambiances pick from.
var Colors = []Color{
	{ID: "rouge", Name: "Rouge", Hex: "#ff2020", rgb: [6]float64{255, 0, 0, 0, 0, 0}},
	{ID: "orange", Name: "Orange", Hex: "#ff7a00", rgb: [6]float64{255, 70, 0, 0, 200, 0}},
	{ID: "ambre", Name: "Ambre", Hex: "#ffb000", rgb: [6]float64{150, 40, 0, 0, 255, 0}},
	{ID: "jaune", Name: "Jaune", Hex: "#ffe600", rgb: [6]float64{255, 190, 0, 0, 120, 0}},
	{ID: "vert", Name: "Vert", Hex: "#18e23c", rgb: [6]float64{0, 255, 0, 0, 0, 0}},
	{ID: "cyan", Name: "Cyan", Hex: "#00e5ff", rgb: [6]float64{0, 200, 255, 0, 0, 0}},
	{ID: "bleu", Name: "Bleu", Hex: "#1e4bff", rgb: [6]float64{0, 0, 255, 0, 0, 0}},
	{ID: "violet", Name: "Violet", Hex: "#8a2bff", rgb: [6]float64{120, 0, 255, 0, 0, 200}},
	{ID: "magenta", Name: "Magenta", Hex: "#ff1fd2", rgb: [6]float64{255, 0, 200, 0, 0, 0}},
	{ID: "rose", Name: "Rose", Hex: "#ff6fa8", rgb: [6]float64{255, 60, 120, 40, 0, 0}},
	{ID: "blanc", Name: "Blanc", Hex: "#ffffff", rgb: [6]float64{255, 255, 255, 255, 0, 0}},
	{ID: "uv", Name: "UV", Hex: "#5b2bff", rgb: [6]float64{0, 0, 80, 0, 0, 255}},
}

func colorByID(id string) Color {
	for _, c := range Colors {
		if c.ID == id {
			return c
		}
	}
	return Colors[0]
}

// wheelNames tells which LEDs of a colour-wheel fixture (Superfly…) make a colour.
var wheelNames = map[string]string{
	"rouge": "red", "orange": "red green", "ambre": "red green", "jaune": "red green", "vert": "green",
	"cyan": "green blue", "bleu": "blue", "violet": "red blue", "magenta": "red blue", "rose": "red blue",
	"blanc": "white", "uv": "blue",
}

// character is what a style does, beyond the colours the user can change.
type character struct {
	pattern   string  // groove look of the pars: chase, pulse, alternate, wave, solid
	decay     float64 // beats a hit takes to fade: short is punchy
	dropDiv   int     // hits per beat in the drop
	buildFast bool    // the build-up speeds up to sixteenths
	phrase    int     // beats between two colour changes, at speed 1
	// Laser of the Mac Mah: colour effect per section, motif libraries and motifs.
	laserColor   map[string]int
	laserStatic  bool // static motifs, softer
	laserMotifs  []int
	laserTurn    float64 // rotation speed 0-1
	laserWave    int
	hardDrop     bool // horizontal flips and white accents on the drop
	superflyTurn float64
	snareWhite   float64 // how much a snare flashes the pars white, 0-1
	lineSteps    bool    // the colour moves on with every sung line
	kickColor    bool    // in the drop, every kick brings the next colour
}

// Style describes one style: its name, the look the user starts from and its character.
type Style struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Defaults model.Ambiance `json:"defaults"`
	ch       character
}

const (
	laserRGB     = 37  // red, green, blue changes
	laserSeven   = 33  // seven colour changes
	laserMixed   = 41  // mixed colours
	laserWater   = 120 // flowing colours
	laserDrawing = 245 // the motif draws itself
)

var (
	yes = ptr(true)
	no  = ptr(false)
)

func ptr(b bool) *bool { return &b }

// Styles lists the styles in the order the app shows them.
var Styles = []Style{
	{ID: model.StyleTechno, Name: "Techno / électro",
		Defaults: model.Ambiance{Colors: []string{"bleu", "violet", "cyan", "blanc"}, Intensity: 1, Strobe: 0.8, Laser: 1, Speed: 1.2, DropBlackout: yes},
		ch: character{pattern: "chase", decay: 0.35, dropDiv: 2, buildFast: true, phrase: 8,
			laserColor:  map[string]int{model.SectionCalm: laserWater, model.SectionGroove: laserRGB, model.SectionBuild: laserMixed, model.SectionDrop: laserMixed},
			laserMotifs: []int{2, 30, 60, 90, 120, 150, 180, 210}, laserTurn: 0.7, hardDrop: true, superflyTurn: 0.8, snareWhite: 0.7, kickColor: true}},
	{ID: model.StyleHouse, Name: "House / disco / dance",
		Defaults: model.Ambiance{Colors: []string{"magenta", "orange", "cyan", "jaune", "vert"}, Intensity: 0.9, Strobe: 0.3, Laser: 0.6, Speed: 1, DropBlackout: yes},
		ch: character{pattern: "alternate", decay: 0.5, dropDiv: 1, buildFast: true, phrase: 8,
			laserColor:  map[string]int{model.SectionCalm: laserWater, model.SectionGroove: laserSeven, model.SectionBuild: laserSeven, model.SectionDrop: laserMixed},
			laserMotifs: []int{10, 40, 70, 100, 130}, laserTurn: 0.45, superflyTurn: 0.6, snareWhite: 0.3, kickColor: true}},
	{ID: model.StyleRap, Name: "Rap / hip-hop",
		Defaults: model.Ambiance{Colors: []string{"violet", "rouge", "ambre"}, Intensity: 0.9, Strobe: 0.5, Laser: 0.5, Speed: 0.9, DropBlackout: yes},
		ch: character{pattern: "pulse", decay: 0.6, dropDiv: 1, phrase: 8,
			laserColor:  map[string]int{model.SectionCalm: laserWater, model.SectionGroove: laserRGB, model.SectionBuild: laserRGB, model.SectionDrop: laserMixed},
			laserMotifs: []int{20, 50, 80, 110}, laserTurn: 0.35, superflyTurn: 0.5, snareWhite: 0.6, lineSteps: true, kickColor: true}},
	{ID: model.StyleRock, Name: "Rock",
		Defaults: model.Ambiance{Colors: []string{"rouge", "ambre", "blanc"}, Intensity: 1, Strobe: 0.6, Laser: 0.4, Speed: 1, DropBlackout: no},
		ch: character{pattern: "alternate", decay: 0.25, dropDiv: 1, phrase: 8,
			laserColor:  map[string]int{model.SectionCalm: laserWater, model.SectionGroove: laserRGB, model.SectionBuild: laserRGB, model.SectionDrop: laserRGB},
			laserMotifs: []int{5, 45, 85, 125}, laserTurn: 0.5, hardDrop: true, superflyTurn: 0.6, snareWhite: 0.8, kickColor: true}},
	{ID: model.StyleMetal, Name: "Métal",
		Defaults: model.Ambiance{Colors: []string{"rouge", "blanc", "orange"}, Intensity: 1, Strobe: 1, Laser: 0.6, Speed: 1.4, DropBlackout: yes},
		ch: character{pattern: "pulse", decay: 0.15, dropDiv: 2, buildFast: true, phrase: 4,
			laserColor:  map[string]int{model.SectionCalm: laserRGB, model.SectionGroove: laserRGB, model.SectionBuild: laserMixed, model.SectionDrop: laserMixed},
			laserMotifs: []int{15, 55, 95, 135, 175}, laserTurn: 0.95, hardDrop: true, superflyTurn: 1, snareWhite: 1, kickColor: true}},
	{ID: model.StylePop, Name: "Pop",
		Defaults: model.Ambiance{Colors: []string{"rose", "cyan", "violet", "jaune"}, Intensity: 0.85, Strobe: 0.2, Laser: 0.5, Speed: 1, DropBlackout: yes},
		ch: character{pattern: "wave", decay: 0.5, dropDiv: 1, phrase: 8,
			laserColor:  map[string]int{model.SectionCalm: laserWater, model.SectionGroove: laserSeven, model.SectionBuild: laserSeven, model.SectionDrop: laserMixed},
			laserMotifs: []int{25, 65, 105, 145}, laserTurn: 0.4, superflyTurn: 0.5, snareWhite: 0.4, lineSteps: true, kickColor: true}},
	{ID: model.StyleVariete, Name: "Variété / chanson",
		Defaults: model.Ambiance{Colors: []string{"ambre", "rose", "violet", "orange"}, Intensity: 0.7, Strobe: 0, Laser: 0.2, Speed: 0.6, DropBlackout: no},
		ch: character{pattern: "solid", decay: 1, dropDiv: 1, phrase: 16,
			laserColor:  map[string]int{model.SectionCalm: laserWater, model.SectionGroove: laserWater, model.SectionBuild: laserDrawing, model.SectionDrop: laserWater},
			laserStatic: true, laserMotifs: []int{8, 24, 40, 56}, laserTurn: 0.15, laserWave: 40, superflyTurn: 0.3, lineSteps: true}},
}

// StyleByID returns the style, or false when unknown.
func StyleByID(id string) (Style, bool) {
	for _, s := range Styles {
		if s.ID == id {
			return s, true
		}
	}
	return Style{}, false
}

// Ambiance returns the look of a style: its defaults, with the user's retouches.
func Ambiance(style string, saved map[string]model.Ambiance) model.Ambiance {
	st, ok := StyleByID(style)
	if !ok {
		st = Styles[0]
	}
	a := st.Defaults
	if s, ok := saved[st.ID]; ok {
		a = s
	}
	return Normalize(a, st.Defaults)
}

// Normalize keeps an ambiance in the ranges the show understands.
func Normalize(a, fallback model.Ambiance) model.Ambiance {
	var colors []string
	for _, c := range a.Colors {
		if _, ok := wheelNames[c]; ok {
			colors = append(colors, c)
		}
	}
	if len(colors) == 0 {
		colors = fallback.Colors
	}
	a.Colors = colors
	a.Intensity = clamp(a.Intensity, 0.1, 1)
	a.Strobe = clamp(a.Strobe, 0, 1)
	a.Laser = clamp(a.Laser, 0, 1)
	if a.Speed == 0 {
		a.Speed = 1
	}
	a.Speed = clamp(a.Speed, 0.5, 2)
	if a.DropBlackout == nil {
		a.DropBlackout = fallback.DropBlackout
	}
	if a.DropBlackout == nil {
		a.DropBlackout = no
	}
	return a
}

// Catalog is what the app needs to show the styles and the palette.
type Catalog struct {
	Styles []Style `json:"styles"`
	Colors []Color `json:"colors"`
}

func GetCatalog() Catalog { return Catalog{Styles: Styles, Colors: Colors} }

// dance is the genre the databases give to any club music: the tempo tells house
// from techno.
const dance = "dance"

var keywords = []struct {
	word   string
	style  string
	weight float64
}{
	{"techno", model.StyleTechno, 1}, {"trance", model.StyleTechno, 1}, {"hardstyle", model.StyleTechno, 1},
	{"drum", model.StyleTechno, 0.8}, {"dubstep", model.StyleTechno, 1}, {"edm", model.StyleTechno, 0.8},
	{"electro", model.StyleTechno, 0.6}, {"électro", model.StyleTechno, 0.6}, {"electronic", model.StyleTechno, 0.3},
	{"house", model.StyleHouse, 1}, {"disco", model.StyleHouse, 1}, {"funk", model.StyleHouse, 0.8},
	{"dance", dance, 0.6},
	{"rap", model.StyleRap, 1}, {"hip", model.StyleRap, 1}, {"drill", model.StyleRap, 1},
	{"r&b", model.StyleRap, 0.7}, {"rnb", model.StyleRap, 0.7}, {"reggaeton", model.StyleRap, 0.6},
	{"afro", model.StyleRap, 0.5}, {"urban", model.StyleRap, 0.6},
	{"metal", model.StyleMetal, 1.3}, {"hardcore", model.StyleMetal, 0.8}, {"grindcore", model.StyleMetal, 1},
	{"rock", model.StyleRock, 0.9}, {"punk", model.StyleRock, 0.9}, {"grunge", model.StyleRock, 1},
	{"indie", model.StyleRock, 0.4}, {"alternati", model.StyleRock, 0.4},
	{"pop", model.StylePop, 0.4}, {"k-pop", model.StylePop, 1}, {"latin", model.StylePop, 0.5},
	{"chanson", model.StyleVariete, 1.2}, {"variét", model.StyleVariete, 1.2}, {"variet", model.StyleVariete, 1.2},
	{"folk", model.StyleVariete, 0.8}, {"singer", model.StyleVariete, 0.8}, {"jazz", model.StyleVariete, 1},
	{"blues", model.StyleVariete, 0.8}, {"soul", model.StyleVariete, 0.6}, {"classi", model.StyleVariete, 1},
	{"country", model.StyleVariete, 0.8}, {"ballad", model.StyleVariete, 0.8}, {"soundtrack", model.StyleVariete, 0.6},
	{"bande originale", model.StyleVariete, 0.6}, {"reggae", model.StyleVariete, 0.6}, {"lounge", model.StyleVariete, 0.8},
}

// Classify reads the genres given by the music databases. It returns "" when none
// is known. bpm splits club music between house and techno.
func Classify(genres []string, bpm float64) string {
	score := map[string]float64{}
	for _, g := range genres {
		g = strings.ToLower(g)
		for _, k := range keywords {
			if strings.Contains(g, k.word) {
				score[k.style] += k.weight
			}
		}
	}
	best, bestScore := "", 0.0
	for _, st := range append([]string{dance}, styleIDs()...) { // fixed order: ties are stable
		if score[st] > bestScore {
			best, bestScore = st, score[st]
		}
	}
	if best == dance {
		if bpm > 0 && bpm < 124 {
			return model.StyleHouse
		}
		return model.StyleTechno
	}
	return best
}

func styleIDs() []string {
	ids := make([]string, len(Styles))
	for i, s := range Styles {
		ids[i] = s.ID
	}
	return ids
}

// Guess names a style from the sound alone, for music no database knows (a DJ
// heard through the microphone). It is a rough guess.
func Guess(m model.Music) string {
	if !m.Listening || m.Level < 0.1 || m.BPM == 0 {
		return ""
	}
	switch {
	case m.Rough > 0.6 && m.BPM >= 140:
		return model.StyleMetal
	case m.Rough > 0.6:
		return model.StyleRock
	case m.Pulse > 0.65 && m.BPM >= 124:
		return model.StyleTechno
	case m.Pulse > 0.65:
		return model.StyleHouse
	case m.Bass > 0.6 && m.Pulse < 0.5:
		return model.StyleRap
	case m.Level < 0.35:
		return model.StyleVariete
	}
	return model.StylePop
}

// Where the style comes from.
const (
	FromTrack  = "morceau" // the genre of the track playing in Spotify
	FromSound  = "oreille" // guessed from the sound
	FromChosen = "choisi"  // forced by the user
)

// Resolver settles the style to show. The track's genre wins; the sound guess
// only changes after holding for a while so the lights do not hop between styles.
type Resolver struct {
	guess      string
	guessSince time.Time
	settled    string
}

// Resolve returns the style and where it comes from.
func (r *Resolver) Resolve(now time.Time, forced string, np model.NowPlaying, m model.Music) (string, string) {
	if _, ok := StyleByID(forced); ok {
		return forced, FromChosen
	}
	if np.Playing && len(np.Genres) > 0 {
		bpm := np.BPM
		if bpm == 0 {
			bpm = m.BPM
		}
		if st := Classify(np.Genres, bpm); st != "" {
			r.settled = st
			return st, FromTrack
		}
	}
	g := Guess(m)
	if g != r.guess {
		r.guess, r.guessSince = g, now
	}
	if g != "" && (r.settled == "" || now.Sub(r.guessSince) >= 12*time.Second) {
		r.settled = g
	}
	if r.settled == "" {
		return model.StyleTechno, ""
	}
	return r.settled, FromSound
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
