package audio

import (
	"math"

	"lumieres/backend/internal/model"
)

// Instruments told apart in the rhythm, in the order of model.Music.Pattern.
const (
	instKick = iota
	instSnare
	instHat
	instCount
)

// Frequency bands of the snare and the hats, in FFT bins of 43 Hz.
const (
	snareBodyFrom, snareBodyTo = 4, 10    // 170-430 Hz: the body of the snare
	snareNoiseFrom, snareNoise = 23, 116  // 1-5 kHz: its rattle
	hatFrom, hatTo             = 140, 372 // 6-16 kHz: hats and cymbals
)

// hitDetector finds the hits of one instrument in the spectral flux of its band:
// a hit is a rise well above the recent average that also reaches a fair share of
// the strongest recent hits.
type hitDetector struct {
	hist   []float64
	pos    int
	prev   float64
	last   float64 // analysis time of the last hit
	count  int64
	minGap float64 // seconds between two hits
	ratio  float64 // share of the recent peak a hit must reach
}

func newDetector(frames int, minGap, ratio float64) *hitDetector {
	return &hitDetector{hist: make([]float64, frames), minGap: minGap, ratio: ratio, last: -1}
}

func (d *hitDetector) feed(v, t float64) bool {
	d.hist[d.pos] = v
	d.pos = (d.pos + 1) % len(d.hist)
	rising := v >= d.prev
	d.prev = v
	mean, sd := meanStd(d.hist)
	peak := 0.0
	for _, x := range d.hist {
		peak = math.Max(peak, x)
	}
	if rising && v > mean+1.5*sd && v > d.ratio*peak && v > 0.02 && t-d.last > d.minGap {
		d.last = t
		d.count++
		return true
	}
	return false
}

// rhythm keeps the grid of the music on top of the beat clock: where bars start,
// which sixteenths each instrument plays, the 8-bar phrases, and where the next
// drop should land.
type rhythm struct {
	snare, hat *hitDetector
	kicks      int64

	downVotes [4]float64 // evidence for each beat (mod 4) being the first of the bar
	downbeat  int
	pattern   [instCount][16]float64
	bar       [instCount][16]bool

	phraseStart int64 // beat where the current 8-bar phrase started, -1 unknown
	buildStart  int64 // beat where the build-up started, -1 when not in one
	dropBeat    int64 // beat the drop is expected on, -1 when none is expected
}

func newRhythm(hopRate float64) rhythm {
	frames := int(2 * hopRate) // two seconds of history
	return rhythm{
		snare: newDetector(frames, 0.12, 0.4), hat: newDetector(frames, 0.06, 0.3),
		phraseStart: -1, buildStart: -1, dropBeat: -1,
	}
}

// beatPos tells where analysis time t falls on the beat grid, in beats; -1 before
// the tempo is known.
func (a *Analyzer) beatPos(t float64) float64 {
	if a.period == 0 {
		return -1
	}
	return float64(a.beats) + (t-(a.nextBeat-a.period))/a.period
}

// bands measures the flux of the snare and hat bands and records their hits. Flux
// values are per bin so that the bands compare.
func (a *Analyzer) bands(diff func(k int) float64, silent bool, kickHit bool) {
	if silent {
		return
	}
	mean := func(from, to int) float64 {
		var s float64
		for k := from; k < to; k++ {
			s += diff(k)
		}
		return s / float64(to-from)
	}
	t := a.now()
	noise := mean(snareNoiseFrom, snareNoise)
	snare := noise + 0.5*mean(snareBodyFrom, snareBodyTo)
	hat := mean(hatFrom, hatTo)
	low := mean(1, kickBins)
	r := &a.rhythm
	// Around a kick the mids rise too: keep those frames out of the snare's
	// history, or every kick would set the bar the snares must reach.
	nearKick := kickHit || t-a.lastOnset < 0.05
	if nearKick || noise < 0.5*low {
		snare = 0
	}
	if r.snare.feed(snare, t) {
		a.hit(instSnare, t)
	}
	if r.hat.feed(hat, t) {
		if t-r.snare.last < 0.04 { // the rattle of a snare is not a hat
			r.hat.count--
		} else {
			a.hit(instHat, t)
		}
	}
}

// hit places a hit on the grid of the bar, and lets the snare tell where bars
// start: it plays on beats 2 and 4.
func (a *Analyzer) hit(inst int, t float64) {
	pos := a.beatPos(t - 0.012) // the flux peaks about one hop after the attack
	if pos < 0 {
		return
	}
	r := &a.rhythm
	slot := mod(int(math.Round(pos*4))-4*r.downbeat, 16)
	r.bar[inst][slot] = true
	if inst == instSnare {
		if b := math.Round(pos); math.Abs(pos-b) < 0.15 {
			r.downVotes[mod(int(b)+1, 4)]++ // snare on beat 2 or 4 → bar starts on the next or the one after
		}
	}
}

// onBeat runs at every beat of the clock.
func (a *Analyzer) onBeat() {
	r := &a.rhythm
	if mod(int(a.beats)-r.downbeat, 4) == 0 { // a bar is over: learn its rhythm
		for i := range instCount {
			for s := range 16 {
				v := 0.0
				if r.bar[i][s] {
					v = 1
				}
				r.pattern[i][s] += 0.3 * (v - r.pattern[i][s])
				r.bar[i][s] = false
			}
		}
	}
	best := r.downbeat
	for c := range 4 {
		r.downVotes[c] *= 0.98
		if r.downVotes[c] > r.downVotes[best]+0.5 {
			best = c
		}
	}
	if best != r.downbeat {
		r.downbeat = best
		r.phraseStart = -1
	}
	b := a.beats
	if r.phraseStart < 0 && mod(int(b)-r.downbeat, 4) == 0 {
		r.phraseStart = b
	}
	// A drop that did not come on time is expected four bars later.
	if r.dropBeat >= 0 && b > r.dropBeat+1 && a.section == model.SectionBuild {
		r.dropBeat += 16
	}
}

// onSection follows the parts of the track: a build-up announces a drop on the
// next phrase boundary at least two bars ahead; a drop starts a phrase on its bar.
func (a *Analyzer) onSection(prev, next string) {
	r := &a.rhythm
	pos := a.beatPos(a.now())
	if pos < 0 {
		return
	}
	b := int64(math.Round(pos))
	switch next {
	case model.SectionDrop:
		r.downVotes[mod(int(b), 4)] += 6 // drops land on the first beat of a bar
		r.phraseStart, r.buildStart, r.dropBeat = b, -1, -1
	case model.SectionBuild:
		r.buildStart = b
		r.dropBeat = a.nextBoundary(b + 8)
	default:
		r.buildStart, r.dropBeat = -1, -1
	}
}

// nextBoundary returns the first 4-bar boundary of the phrase at or after beat b.
func (a *Analyzer) nextBoundary(b int64) int64 {
	r := &a.rhythm
	origin := r.phraseStart
	if origin < 0 {
		origin = int64(r.downbeat)
	}
	k := (b - origin + 15) / 16
	if b-origin < 0 {
		k = 0
	}
	return origin + 16*k
}

// rhythmState copies the grid into a Music.
func (a *Analyzer) rhythmState(m *model.Music) {
	r := &a.rhythm
	m.Downbeat = r.downbeat
	m.PhraseStart = r.phraseStart
	m.BuildStart = r.buildStart
	m.DropBeat = r.dropBeat
	m.Kicks, m.Snares, m.Hats = r.kicks, r.snare.count, r.hat.count
	m.Pattern = r.pattern
	m.BassGap, m.Slams = a.bassGap, a.slams
	if r.phraseStart >= 0 && a.beats >= r.phraseStart {
		m.Bar = int((a.beats-r.phraseStart)/4)%8 + 1
	}
}

func mod(a, n int) int { return ((a % n) + n) % n }
