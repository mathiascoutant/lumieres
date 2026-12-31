// Package tracks remembers the tracks the server has heard, so that the show knows
// their drops and choruses ahead the next times.
package tracks

import (
	"math"
	"sort"

	"lumieres/backend/internal/model"
)

const binRate = 100 // values per second of a Map

// Map is what one play of a track sounded like, every hundredth of a second.
type Map struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	From  float64 `json:"from"` // position of the first value, seconds
	Flux  []byte  `json:"flux"` // attacks: every note and hit makes it jump
	Bass  []byte  `json:"bass"` // half dB, see level
	Loud  []byte  `json:"loud"`
}

func (m *Map) seconds() float64 { return float64(len(m.Flux)) / binRate }

func (m *Map) at(i int) float64 { return m.From + float64(i)/binRate }

func toByte(db float64) byte { return byte(math.Max(0, math.Min(255, math.Round((db+100)*2)))) }

func level(b byte) float64 { return float64(b)/2 - 100 }

// Section is a stretch of a track. Kind is one of model.Section*.
type Section struct {
	Start, End float64
	Kind       string
	Chorus     bool // fuller than what comes before, without being a drop
}

// Structure is what the show needs to know ahead, in seconds from the start of the track.
type Structure struct {
	Drops    []float64 // the full bass comes back after a break or a build-up
	Lifts    []float64 // the music gets fuller: a chorus starts
	Sections []Section // sorted, without a hole
}

// At returns the section at t.
func (s Structure) At(t float64) (Section, bool) {
	i := sort.Search(len(s.Sections), func(i int) bool { return s.Sections[i].End > t })
	if i == len(s.Sections) || t < s.Sections[i].Start {
		return Section{}, false
	}
	return s.Sections[i], true
}

// power answers the mean level, in dB, of any stretch at once.
type power []float64

func newPower(v []byte) power {
	p := make(power, len(v)+1)
	for i, b := range v {
		p[i+1] = p[i] + math.Pow(10, level(b)/10)
	}
	return p
}

func (p power) mean(from, to int) float64 {
	from, to = max(0, from), min(len(p)-1, to)
	if to <= from {
		return -100
	}
	return 10 * math.Log10((p[to]-p[from])/float64(to-from)+1e-10)
}

const (
	dropRise = 6.0 // dB the bass gains when a drop lands
	dropFull = 4.0 // dB below the strongest bass of the track, at most, once landed
	liftRise = 2.5 // dB the whole music gains when a chorus starts
	apart    = 8.0 // seconds between two landmarks
)

// Analyse finds the landmarks of a track. Unlike the live analysis it knows what
// comes after each moment, so a short fill is never taken for a drop.
func Analyse(m *Map) Structure {
	n := len(m.Flux)
	if n < 20*binRate {
		return Structure{}
	}
	bass, loud := newPower(m.Bass), newPower(m.Loud)
	refBass, refLoud := upper(bass, n), upper(loud, n)

	var st Structure
	drops := peaks(n, func(i int) float64 {
		after, before := bass.mean(i, i+4*binRate), bass.mean(i-3*binRate, i)
		if i < 3*binRate { // the start of the track, or of what was heard of it
			return 0
		}
		if after < refBass-dropFull || after-before < dropRise {
			return 0
		}
		return after - before
	})
	for _, i := range drops {
		st.Drops = append(st.Drops, m.at(attack(m, bass, i)))
	}
	lifts := peaks(n, func(i int) float64 {
		after, before := loud.mean(i, i+8*binRate), loud.mean(i-6*binRate, i)
		if i < 6*binRate || after < refLoud-2 || after-before < liftRise {
			return 0
		}
		return after - before
	})
	for _, i := range lifts {
		t := m.at(attack(m, loud, i))
		if near(st.Drops, t, apart) {
			continue
		}
		st.Lifts = append(st.Lifts, t)
	}
	st.Sections = sections(m, bass, loud, refBass, refLoud, st)
	return st
}

// upper is the level of the fullest seconds of the track.
func upper(p power, n int) float64 {
	var v []float64
	for i := 0; i+binRate <= n; i += binRate / 2 {
		v = append(v, p.mean(i, i+binRate))
	}
	sort.Float64s(v)
	return v[len(v)*9/10]
}

// peaks returns where score is the highest around, at least apart seconds from each other.
func peaks(n int, score func(i int) float64) []int {
	const step = binRate / 20
	var at []int
	var best []float64
	for i := 0; i < n; i += step {
		v := score(i)
		if v <= 0 {
			continue
		}
		if k := len(at) - 1; k >= 0 && float64(i-at[k])/binRate < apart {
			if v > best[k] {
				at[k], best[k] = i, v
			}
			continue
		}
		at, best = append(at, i), append(best, v)
	}
	return at
}

// attack finds the very hit that opens a part known to start around i.
func attack(m *Map, p power, i int) int {
	const reach = binRate * 6 / 10
	// The kicks that follow: a softer note just before the first of them is a pickup.
	kick := math.Inf(-1)
	for j := i; j < min(len(m.Flux)-8, i+2*binRate); j++ {
		kick = math.Max(kick, p.mean(j, j+8))
	}
	best, bestScore := i, math.Inf(-1)
	for j := max(1, i-reach); j < min(len(m.Flux)-1, i+reach); j++ {
		rise := p.mean(j, j+8) - p.mean(j-20, j-1)
		score := rise + 12*float64(m.Flux[j])/255 - 4*math.Abs(float64(j-i))/reach - 2*math.Max(0, kick-3-p.mean(j+2, j+10))
		if score > bestScore {
			best, bestScore = j, score
		}
	}
	// The rise may start before the hit itself: go to where it is heard in full.
	full := p.mean(best+5, best+25) - 5
	for j := best; j < min(best+15, len(m.Flux)-2); j++ {
		if p.mean(j, j+2) >= full {
			return j
		}
	}
	return best
}

func near(ts []float64, t, within float64) bool {
	for _, x := range ts {
		if math.Abs(x-t) < within {
			return true
		}
	}
	return false
}

// dropLasts is how long a drop is played before the track counts as groove again.
const dropLasts = 30

func sections(m *Map, bass, loud power, refBass, refLoud float64, st Structure) []Section {
	n := len(m.Flux)
	const step = binRate / 10
	marks := append(append([]float64(nil), st.Drops...), st.Lifts...)
	kindAt := func(i int) string {
		// Windows never reach over a landmark: the part before it stays what it is
		// up to the very hit.
		from, to := i-binRate, i+binRate
		for _, t := range marks {
			if k := int(math.Round((t - m.From) * binRate)); k <= i {
				from = max(from, k)
			} else {
				to = min(to, k)
			}
		}
		switch {
		case loud.mean(from, to) < refLoud-14:
			return model.SectionCalm
		case bass.mean(from, to) < refBass-7:
			return model.SectionBuild // the music goes on without its bass
		}
		return model.SectionGroove
	}
	var out []Section
	add := func(s Section) {
		if k := len(out) - 1; k >= 0 && out[k].Kind == s.Kind && out[k].Chorus == s.Chorus && !near(marks, s.Start, 0.02) {
			out[k].End = s.End
			return
		}
		out = append(out, s)
	}
	// Cut at the landmarks, then read each stretch between them.
	cuts := []int{0, n}
	for _, t := range marks {
		cuts = append(cuts, int(math.Round((t-m.From)*binRate)))
	}
	sort.Ints(cuts)
	for c := 0; c+1 < len(cuts); c++ {
		start := m.at(cuts[c])
		dropping, chorus := near(st.Drops, start, 0.02), near(st.Lifts, start, 0.02)
		weak := 0
		for i := cuts[c]; i < cuts[c+1]; i += step {
			s := Section{Start: m.at(i), End: m.at(min(i+step, cuts[c+1])), Kind: kindAt(i)}
			if s.Kind == model.SectionGroove {
				weak = 0
			} else {
				weak++
			}
			if weak > 20 || m.at(i)-start > dropLasts { // two seconds without its bass: it is over
				dropping, chorus = false, false
			}
			switch {
			case dropping:
				s.Kind = model.SectionDrop
			case chorus:
				s.Kind, s.Chorus = model.SectionGroove, true
			}
			if s.End-s.Start > 0.02 {
				add(s)
			}
		}
	}
	return smoothed(out, marks)
}

// smoothed removes the parts too short to be worth a change of lights.
func smoothed(in []Section, marks []float64) []Section {
	var out []Section
	for _, s := range in {
		k := len(out) - 1
		if k >= 0 && !near(marks, s.Start, 0.02) && (s.End-s.Start < 2 || out[k].Kind == s.Kind && out[k].Chorus == s.Chorus) {
			out[k].End = s.End
			continue
		}
		out = append(out, s)
	}
	return out
}
