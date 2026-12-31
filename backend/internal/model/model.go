// Package model holds the documents shared by the store, the DMX engine and the API.
package model

import (
	"errors"
	"fmt"
	"strings"
)

// Channel types understood by the engine and the 3D preview.
const (
	ChDimmer  = "dimmer"
	ChRed     = "red"
	ChGreen   = "green"
	ChBlue    = "blue"
	ChWhite   = "white"
	ChAmber   = "amber"
	ChUV      = "uv"
	ChStrobe  = "strobe"
	ChPan     = "pan"
	ChTilt    = "tilt"
	ChSpeed   = "speed"
	ChFog     = "fog"
	ChFan     = "fan"
	ChPattern = "pattern"
	ChColor   = "color"
	ChMode    = "mode"
	ChGeneric = "generic"
)

// Fixture categories.
const (
	CatPar    = "par"
	CatBar    = "bar"
	CatWash   = "wash"
	CatMoving = "moving"
	CatStrobe = "strobe"
	CatFog    = "fog"
	CatLaser  = "laser"
	CatOther  = "other"
)

// Places a fixture can be attached to on the stage.
const (
	MountTruss     = "truss"
	MountTBarLeft  = "tbar-left"
	MountTBarRight = "tbar-right"
	MountFloor     = "floor"
)

// Channel is one DMX slot of a fixture. Key is unique within the fixture and is
// what scene looks and live values refer to.
type Channel struct {
	Key     string  `json:"key" bson:"key"`
	Type    string  `json:"type" bson:"type"`
	Label   string  `json:"label" bson:"label"`
	Default int     `json:"default" bson:"default"`
	Ranges  []Range `json:"ranges,omitempty" bson:"ranges,omitempty"`
}

// Range is what a slice of a channel's values does on the real fixture, as published
// in the fixture catalogs. Kind marks the values the 3D preview has to interpret.
type Range struct {
	From  int    `json:"from" bson:"from"`
	To    int    `json:"to" bson:"to"`
	Label string `json:"label" bson:"label"`
	Kind  string `json:"kind,omitempty" bson:"kind,omitempty"`
}

// Range kinds.
const (
	KindOpen   = "open"
	KindClosed = "closed"
	KindStrobe = "strobe"
)

// BarcodeLink remembers which catalog fixture a scanned barcode belongs to.
type BarcodeLink struct {
	Code string `json:"code" bson:"_id"`
	Ref  string `json:"ref" bson:"ref"`
	Name string `json:"name" bson:"name"`
}

// Placement locates a fixture in the room. On a bar only X is free (Y and Z come
// from the bar itself). Tilt 0 points straight down, 90 toward the audience,
// 180 straight up. Pan rotates around the vertical axis.
type Placement struct {
	Mount string  `json:"mount" bson:"mount"`
	X     float64 `json:"x" bson:"x"`
	Z     float64 `json:"z" bson:"z"`
	Tilt  float64 `json:"tilt" bson:"tilt"`
	Pan   float64 `json:"pan" bson:"pan"`
}

type Fixture struct {
	ID        string    `json:"id" bson:"_id"`
	Name      string    `json:"name" bson:"name"`
	Model     string    `json:"model" bson:"model"`
	Mode      string    `json:"mode" bson:"mode"`
	Ref       string    `json:"ref" bson:"ref"`                           // catalog reference, empty when entered by hand
	RdmUID    string    `json:"rdmUid,omitempty" bson:"rdmUid,omitempty"` // set when found by detection
	Category  string    `json:"category" bson:"category"`
	Address   int       `json:"address" bson:"address"`
	Channels  []Channel `json:"channels" bson:"channels"`
	BeamAngle float64   `json:"beamAngle" bson:"beamAngle"`
	Placement Placement `json:"placement" bson:"placement"`
	// Fog tunes what the hold-to-fire button sends. Nil means full output and fan.
	Fog *FogSettings `json:"fog,omitempty" bson:"fog,omitempty"`
}

// FogSettings are percentages, like in the menus of the machines.
type FogSettings struct {
	Heavy  bool `json:"heavy" bson:"heavy"` // low-lying fog: its own button, and longer bursts
	Output int  `json:"output" bson:"output"`
	Fan    int  `json:"fan" bson:"fan"`
}

// FogButton gives the settings of the hold-to-fire button.
func (f *Fixture) FogButton() FogSettings {
	if f.Fog == nil {
		return FogSettings{Output: 100, Fan: 100}
	}
	return *f.Fog
}

// Validate normalises a fixture and rejects values the engine cannot use.
func (f *Fixture) Validate() error {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		return errors.New("le nom de l'appareil est obligatoire")
	}
	if f.Address < 1 || f.Address > 512 {
		return fmt.Errorf("adresse DMX %d invalide (1 à 512)", f.Address)
	}
	if len(f.Channels) == 0 {
		return errors.New("un appareil doit avoir au moins un canal")
	}
	if f.Address+len(f.Channels)-1 > 512 {
		return fmt.Errorf("l'appareil dépasse le canal 512 (adresse %d + %d canaux)", f.Address, len(f.Channels))
	}
	seen := map[string]bool{}
	for i := range f.Channels {
		c := &f.Channels[i]
		if c.Type == "" {
			c.Type = ChGeneric
		}
		if c.Key == "" || seen[c.Key] {
			c.Key = fmt.Sprintf("%s_%d", c.Type, i+1)
		}
		seen[c.Key] = true
		c.Default = clampInt(c.Default, 0, 255)
	}
	if f.BeamAngle <= 0 {
		f.BeamAngle = 25
	}
	if f.Fog != nil {
		f.Fog.Output = clampInt(f.Fog.Output, 0, 100)
		f.Fog.Fan = clampInt(f.Fog.Fan, 0, 100)
	}
	if f.Placement.Mount == "" {
		f.Placement.Mount = MountTruss
	}
	return nil
}

// Profile is a reusable template used to create fixtures.
type Profile struct {
	ID        string    `json:"id" bson:"_id"`
	Name      string    `json:"name" bson:"name"`
	Category  string    `json:"category" bson:"category"`
	Channels  []Channel `json:"channels" bson:"channels"`
	BeamAngle float64   `json:"beamAngle" bson:"beamAngle"`
	Builtin   bool      `json:"builtin" bson:"-"`
}

// Look maps fixture id -> channel key -> DMX value (0-255).
// The key "dimmer" also works on fixtures without a dimmer channel: the engine
// then scales their colour channels.
type Look map[string]map[string]int

type Step struct {
	ID         string `json:"id" bson:"id"`
	Name       string `json:"name" bson:"name"`
	DurationMs int    `json:"durationMs" bson:"durationMs"`
	FadeMs     int    `json:"fadeMs" bson:"fadeMs"`
	Looks      Look   `json:"looks" bson:"looks"`
	// Section is the part of the music this step belongs to when the scene follows
	// the music: one of the Section* values, or empty for "any".
	Section string `json:"section,omitempty" bson:"section,omitempty"`
}

type Scene struct {
	ID    string `json:"id" bson:"_id"`
	Name  string `json:"name" bson:"name"`
	Color string `json:"color" bson:"color"`
	Loop  bool   `json:"loop" bson:"loop"`
	// BPM is the tempo the step durations were written for. Following the music
	// stretches them to the tempo heard. Zero keeps the durations as written.
	BPM   int    `json:"bpm,omitempty" bson:"bpm,omitempty"`
	Steps []Step `json:"steps" bson:"steps"`
}

// Parts of a track, as told by the audio analysis.
const (
	SectionCalm   = "calme"
	SectionGroove = "groove"
	SectionBuild  = "montee"
	SectionDrop   = "drop"
)

// Where the music is heard from.
const (
	MusicSourceSpotify = "spotify" // what Spotify plays on this Mac, and nothing else
	MusicSourceMic     = "micro"
)

// Music is what the server hears: tempo, energy and the part of the track.
type Music struct {
	Listening bool    `json:"listening"`
	Error     string  `json:"error,omitempty"`
	Source    string  `json:"source"` // MusicSource* chosen by the user
	Device    string  `json:"device"` // name of the input actually heard
	BPM       float64 `json:"bpm"`
	Level     float64 `json:"level"` // overall energy, 0-1
	Bass      float64 `json:"bass"`  // kick energy, 0-1
	Section   string  `json:"section"`
	Beats     int64   `json:"beats"` // counts every beat heard, to sync steps on it
	// Character of the sound, 0-1, used to guess the style when the track is unknown.
	Bright float64 `json:"bright"` // treble against bass: cymbals, synths, distorted guitars
	Rough  float64 `json:"rough"`  // noisy mids: distorted guitars, shouted vocals
	Pulse  float64 `json:"pulse"`  // how regularly a kick lands on the beat
	// Bar is the bar within the 8-bar phrase, 1-8, 0 while unknown.
	Bar int `json:"bar"`

	// Beat grid for the automatic show; not sent to the app.
	BeatPos     float64 `json:"-"` // beats heard so far, continuous, ahead by the light lead
	Downbeat    int     `json:"-"` // beat number (mod 4) on which bars start
	PhraseStart int64   `json:"-"` // beat where the current 8-bar phrase started, -1 unknown
	BuildStart  int64   `json:"-"` // beat where the build-up started, -1 when not in one
	DropBeat    int64   `json:"-"` // beat the next drop is expected on, -1 when none
	Kicks       int64   `json:"-"` // hits heard so far, per instrument
	Snares      int64   `json:"-"`
	Hats        int64   `json:"-"`
	// Pattern tells, for the kick, the snare and the hats, how often each
	// sixteenth of the bar is hit (0-1), so the show can fire on the grid itself.
	Pattern [3][16]float64 `json:"-"`
	// BassGap is how far, in dB, the bass of the last 8 s sits below the strongest
	// bass of the track: a big drop comes after a long gap.
	BassGap float64 `json:"-"`
	// Slams counts the kicks that brought the full bass back after such a gap.
	Slams int64 `json:"-"`
}

// MinStepMs is the shortest step the engine plays.
const MinStepMs = 100

func (s *Scene) Validate() error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		return errors.New("le nom de la scène est obligatoire")
	}
	if s.Steps == nil {
		s.Steps = []Step{}
	}
	for i := range s.Steps {
		st := &s.Steps[i]
		if st.DurationMs < MinStepMs {
			st.DurationMs = MinStepMs
		}
		st.FadeMs = clampInt(st.FadeMs, 0, st.DurationMs)
		if st.Looks == nil {
			st.Looks = Look{}
		}
		switch st.Section {
		case "", SectionCalm, SectionGroove, SectionBuild, SectionDrop:
		default:
			st.Section = ""
		}
	}
	s.BPM = clampInt(s.BPM, 0, 300)
	return nil
}

// Truss describes the BoomTone DJ LT3: two tripods, a 3 m central bar between
// them and a T-bar on top of each tripod. Height is the bar height above the
// stage deck (the LT3 goes up to 4 m).
type Truss struct {
	X      float64 `json:"x" bson:"x"`
	Z      float64 `json:"z" bson:"z"`
	Height float64 `json:"height" bson:"height"`
	Width  float64 `json:"width" bson:"width"`
}

type Stage struct {
	RoomWidth   float64 `json:"roomWidth" bson:"roomWidth"`
	RoomLength  float64 `json:"roomLength" bson:"roomLength"`
	RoomHeight  float64 `json:"roomHeight" bson:"roomHeight"`
	StageWidth  float64 `json:"stageWidth" bson:"stageWidth"`
	StageDepth  float64 `json:"stageDepth" bson:"stageDepth"`
	StageHeight float64 `json:"stageHeight" bson:"stageHeight"`
	HouseLights float64 `json:"houseLights" bson:"houseLights"`
	Truss       Truss   `json:"truss" bson:"truss"`
}

func DefaultStage() Stage {
	return Stage{
		RoomWidth: 14, RoomLength: 22, RoomHeight: 4.4,
		StageWidth: 7, StageDepth: 4, StageHeight: 0.9,
		HouseLights: 0,
		Truss:       Truss{X: 0, Z: 2.6, Height: 2.4, Width: 3},
	}
}

// Settings configures the DMX output. An empty ArtnetTarget means "use the node
// answering ArtPoll, or broadcast if there is none".
type Settings struct {
	ArtnetTarget string `json:"artnetTarget" bson:"artnetTarget"`
	Universe     int    `json:"universe" bson:"universe"`
	// Ambiances keeps the user's retouches of the automatic show, by style.
	Ambiances map[string]Ambiance `json:"ambiances,omitempty" bson:"ambiances,omitempty"`
	// LeadMs sends the lights that much ahead of the beat heard, to make up for
	// the trip to the fixtures; nil means the default. A Bluetooth speaker plays
	// late: the lead then goes negative.
	LeadMs *int `json:"leadMs,omitempty" bson:"leadMs,omitempty"`
}

// Sound is a shortcut of the sound board. Its files live next to the show file on
// the server, not in MongoDB.
type Sound struct {
	ID         string  `json:"id" bson:"_id"`
	Name       string  `json:"name" bson:"name"`
	Icon       string  `json:"icon" bson:"icon"`   // name of a built-in icon
	Image      string  `json:"image" bson:"image"` // file of the user's own icon, replaces Icon when set
	Color      string  `json:"color" bson:"color"`
	Volume     float64 `json:"volume" bson:"volume"` // 0-1
	File       string  `json:"file" bson:"file"`
	FileName   string  `json:"fileName" bson:"fileName"`     // as the user named it
	DurationMs int     `json:"durationMs" bson:"durationMs"` // without the silence at the end
	CreatedAt  int64   `json:"createdAt" bson:"createdAt"`   // ms, orders the board
}

func (s *Sound) Validate() error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		return errors.New("le texte du son est obligatoire")
	}
	if s.File == "" {
		return errors.New("choisis le fichier audio du son")
	}
	s.Volume = max(0, min(1, s.Volume))
	return nil
}

// Styles of music the automatic show knows.
const (
	StyleTechno  = "techno"
	StyleHouse   = "house"
	StyleRap     = "rap"
	StyleRock    = "rock"
	StyleMetal   = "metal"
	StylePop     = "pop"
	StyleVariete = "variete"
)

// Ambiance is what the user can retouch in the look of a style.
type Ambiance struct {
	Colors    []string `json:"colors" bson:"colors"`       // palette names, see show.Colors
	Intensity float64  `json:"intensity" bson:"intensity"` // 0-1
	Strobe    float64  `json:"strobe" bson:"strobe"`       // 0-1: how much the strobes fire
	Laser     float64  `json:"laser" bson:"laser"`         // 0-1: 0 keeps the laser off
	Speed     float64  `json:"speed" bson:"speed"`         // 0.5-2: how fast colours and motifs change
	// DropBlackout darkens everything for about half a second before a big drop,
	// so that it hits harder. Nil means the style's default.
	DropBlackout *bool `json:"dropBlackout,omitempty" bson:"dropBlackout,omitempty"`
}

// NowPlaying is the track played on the Mac, as told by Spotify, with what the
// public music databases say about it.
type NowPlaying struct {
	App      string   `json:"app"`
	Title    string   `json:"title"`
	Artist   string   `json:"artist"`
	Album    string   `json:"album"`
	Playing  bool     `json:"playing"`
	Looking  bool     `json:"looking"` // the genre is being looked up
	Genres   []string `json:"genres"`
	BPM      float64  `json:"bpm"` // published tempo, 0 when unknown
	ID       string   `json:"id"`
	Position float64  `json:"position"` // seconds into the track
	Duration float64  `json:"duration"` // seconds
	Artwork  string   `json:"artwork"`  // address of the cover, "" when unknown
	Lyrics   bool     `json:"lyrics"`   // time-synced lyrics were found: the structure is known ahead
}

// LyricLine is a sung line, as dated by a time-synced lyrics database. Only its
// timing and repetitions are used, to know the structure of the track ahead.
type LyricLine struct {
	T    float64 // seconds into the track
	Text string  // empty for an instrumental mark
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
