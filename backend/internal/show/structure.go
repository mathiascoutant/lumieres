package show

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"lumieres/backend/internal/model"
	"lumieres/backend/internal/tracks"
)

// Kinds of parts of a track, as read from its dated lyrics.
const (
	PartSung         = "voix"
	PartChorus       = "refrain"
	PartInstrumental = "instrumental"
)

// Part is a stretch of the track, in seconds.
type Part struct {
	Start, End float64
	Kind       string
}

// Cues is what is known ahead about the track playing: where it is and how it
// goes on. Pos already includes the light lead.
type Cues struct {
	Known bool
	Pos   float64   // seconds into the track
	Parts []Part    // sorted
	Lines []float64 // start of each sung line, sorted

	// Exact tells that the track was heard before: Pos is then right to the hundredth
	// of a second, and what follows is known.
	Exact    bool
	Drops    []float64
	Lifts    []float64 // the music gets fuller: a chorus starts
	Sections []tracks.Section
}

// drops lists the moments a drop may land.
func (c Cues) drops() []float64 {
	if c.Exact {
		return c.Drops
	}
	return DropTimes(c.Parts)
}

// section is the part of the track playing, "" when not known for sure.
func (c Cues) section() (kind string, chorus bool) {
	if !c.Exact {
		return "", false
	}
	st, _ := tracks.Structure{Sections: c.Sections}.At(c.Pos)
	return st.Kind, st.Chorus
}

// Structure reads the parts of a track from its dated lyrics: sung lines, the
// lines that come back (the chorus), and the gaps between them where the music
// plays alone (intro, drops, solos, outro).
func Structure(lines []model.LyricLine, duration float64) (parts []Part, starts []float64) {
	var sung []model.LyricLine
	count := map[string]int{}
	for _, l := range lines {
		if k := normalize(l.Text); k != "" {
			sung = append(sung, l)
			count[k]++
		}
	}
	if len(sung) < 4 {
		return nil, nil
	}
	// How long a line lasts: the usual gap between two lines.
	var gaps []float64
	for i := 1; i < len(sung); i++ {
		if g := sung[i].T - sung[i-1].T; g > 0 {
			gaps = append(gaps, g)
		}
	}
	sort.Float64s(gaps)
	typical := math.Max(1.5, math.Min(5, gaps[len(gaps)/2])) * 1.3

	// A blank line in the lyrics marks the end of the singing.
	silentAt := map[int]float64{} // sung line index -> time the singing stops after it
	for _, l := range lines {
		if normalize(l.Text) != "" {
			continue
		}
		j := sort.Search(len(sung), func(i int) bool { return sung[i].T >= l.T }) - 1
		if s, ok := silentAt[j]; j >= 0 && (!ok || l.T < s) {
			silentAt[j] = l.T
		}
	}

	for i, l := range sung {
		starts = append(starts, l.T)
		end := l.T + typical
		if i+1 < len(sung) {
			end = math.Min(end, sung[i+1].T)
		}
		if s, ok := silentAt[i]; ok && s > l.T {
			end = math.Min(end, s)
		}
		kind := PartSung
		if count[normalize(l.Text)] >= 2 {
			kind = PartChorus
		}
		if n := len(parts); n > 0 && parts[n-1].Kind == kind && l.T-parts[n-1].End < 3 {
			parts[n-1].End = end
			continue
		}
		parts = append(parts, Part{Start: l.T, End: end, Kind: kind})
	}
	// The gaps of at least 4 s are instrumental.
	var out []Part
	cursor := 0.0
	for _, p := range parts {
		if p.Start-cursor >= 4 {
			out = append(out, Part{Start: cursor, End: p.Start, Kind: PartInstrumental})
		}
		out = append(out, p)
		cursor = p.End
	}
	if duration > cursor+4 {
		out = append(out, Part{Start: cursor, End: duration, Kind: PartInstrumental})
	}
	return out, starts
}

func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// partAt returns the index of the part playing at t, or -1.
func partAt(parts []Part, t float64) int {
	for i, p := range parts {
		if t >= p.Start && t < p.End {
			return i
		}
	}
	return -1
}

// nextPart returns the index of the first part starting after t, or -1.
func nextPart(parts []Part, t float64) int {
	for i, p := range parts {
		if p.Start > t {
			return i
		}
	}
	return -1
}

// DropTimes lists the moments the music goes on alone after the voice: in dance
// music, where the drops land.
func DropTimes(parts []Part) []float64 {
	var out []float64
	for i := 1; i < len(parts); i++ {
		if parts[i].Kind == PartInstrumental && parts[i-1].Kind != PartInstrumental {
			out = append(out, parts[i].Start)
		}
	}
	return out
}
