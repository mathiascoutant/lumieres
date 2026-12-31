// Package audio listens to the room through the Mac's microphone and tells the
// engine the tempo, the energy and the part of the track being played.
package audio

import (
	"math"
	"sort"

	"lumieres/backend/internal/model"
)

const (
	hop          = 512  // samples per analysis frame
	window       = 1024 // FFT size: 43 Hz per bin at 44.1 kHz
	kickBins     = 4    // bins 1-3: 40-130 Hz, where the kick lives
	brightBin    = 70   // 3 kHz and up: cymbals, hats, distortion
	roughFrom    = 23   // 1-5 kHz, where distorted guitars fill the spectrum
	roughTo      = 116
	fluxSeconds  = 8  // onset history used to find the tempo
	tempoMemory  = 20 // seconds the evidence for a tempo lasts
	levelSeconds = 40 // loudness history the energy is compared with
	minBPM       = 80
	maxBPM       = 180
	silenceDB    = -58 // below this the room is considered silent
	dropSeconds  = 30  // how long a drop lasts before the track counts as groove again
)

// Hop is what one analysis frame, about a hundredth of a second, sounded like.
type Hop struct {
	At     float64 // seconds, on the analysis clock
	Flux   float64 // how much the spectrum rose: notes and hits
	Bass   float64 // dB
	Loud   float64 // dB
	Ducked bool    // the music was held low under a sound: its levels mean nothing
}

// Analyzer turns raw samples into tempo, energy and section. It is not safe for
// concurrent use: the Listener serialises the calls.
type Analyzer struct {
	rate    float64
	hopRate float64 // analysis frames per second

	buf []float32 // samples waiting for a full hop

	onHop  func(Hop)
	ducked bool

	// One-pole filters splitting the kick from the rest.
	lowA, low1, low2 float64

	ring    []float64 // last window samples
	hann    []float64
	re, im  []float64
	prevMag []float64 // log magnitudes of the previous frame
	flux    []float64 // spectral flux of the whole spectrum, one value per hop: drives the tempo
	kick    []float64 // spectral flux of the kick bins: tells when a kick hits
	fluxPos int
	hops    int64

	period    float64 // seconds per beat, 0 until found
	candidate float64 // a new tempo waiting for confirmation
	confirms  int     // how many estimates in a row agreed with the candidate
	prevKick  float64
	prevOnset float64 // the kick before lastOnset
	hint      float64 // tempo told by the track's metadata, 0 when unknown

	// Character of the sound, smoothed over a few seconds.
	bright, rough, pulse float64
	nextBeat             float64 // seconds, on the analysis clock
	beats                int64
	lastOnset            float64
	sinceTempo           int
	tempo                []float64 // evidence for each beat period, in hops, since the track started
	estimates            int
	tempoFrom            int64 // hop the tempo may be told from

	rhythm rhythm
	diff   []float64 // rise of each FFT bin in the current frame

	loud, bass          float64 // smoothed dB values
	loudHist, bassHist  []float64
	histPos, histFilled int
	histEvery           int

	// Drops: the bass comes back at full after a long gap.
	bassFast         float64   // dB, follows each kick
	bassRef, bassGap float64   // dB: strongest bass of the track, gap of the last 8 s below it
	peak             float64   // dB: strongest bass of the current half second
	peaks            []float64 // the last ones
	peakRef, peakGap float64   // dB: kicks of the full parts, and how far below the last seconds are
	slams            int64
	slamAt           float64 // last slam, on the analysis clock

	level, bassLevel  float64
	absLevel          float64
	direct            bool
	ceiling           float64 // dB: how loud the full parts are, 0 until known
	relLevel, relBass float64
	section           string
	pending           string
	pendingSince      float64
	sectionSince      float64
}

func NewAnalyzer(sampleRate float64) *Analyzer {
	a := &Analyzer{rate: sampleRate, hopRate: sampleRate / hop, section: model.SectionCalm}
	a.lowA = 1 - math.Exp(-2*math.Pi*150/sampleRate)
	a.flux = make([]float64, int(fluxSeconds*a.hopRate))
	a.kick = make([]float64, len(a.flux))
	a.ring = make([]float64, window)
	a.re, a.im = make([]float64, window), make([]float64, window)
	a.prevMag = make([]float64, window/2+1)
	a.diff = make([]float64, window/2+1)
	a.rhythm = newRhythm(a.hopRate)
	a.hann = make([]float64, window)
	for i := range a.hann {
		a.hann[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/window)
	}
	a.histEvery = int(a.hopRate / 10) // loudness history at 10 Hz
	a.loudHist = make([]float64, levelSeconds*10)
	a.bassHist = make([]float64, levelSeconds*10)
	a.loud, a.bass = silenceDB, silenceDB
	return a
}

// SetDirectFeed tells that the samples come straight from the player rather than
// through a microphone. How loud they are then depends on the volume set in the
// player: the levels are read against the loudest parts heard.
func (a *Analyzer) SetDirectFeed(direct bool) { a.direct = direct }

// offset brings a level to the scale of a room heard by a microphone.
func (a *Analyzer) offset() float64 {
	if !a.direct || a.ceiling == 0 {
		return 0
	}
	return a.ceiling - fullRoom
}

// fullRoom is how loud, in dB, a microphone hears the full parts of a track.
const fullRoom = -17

// SetTempoHint tells the tempo the track is known to have, which settles the
// half-or-double tempo doubt at once. Zero forgets it.
func (a *Analyzer) SetTempoHint(bpm float64) {
	for bpm > 0 && bpm < minBPM {
		bpm *= 2
	}
	for bpm > maxBPM {
		bpm /= 2
	}
	a.hint = bpm
}

// OnHop hands every analysis frame over.
func (a *Analyzer) OnHop(f func(Hop)) { a.onHop = f }

// SetDucked tells that the music is held low under a sound: the energy and the part
// of the track stay what they were.
func (a *Analyzer) SetDucked(on bool) { a.ducked = on }

// Write feeds mono samples in [-1, 1].
func (a *Analyzer) Write(samples []float32) {
	a.buf = append(a.buf, samples...)
	for len(a.buf) >= hop {
		a.frame(a.buf[:hop])
		a.buf = a.buf[hop:]
	}
	if cap(a.buf) > 8*hop {
		a.buf = append([]float32(nil), a.buf...)
	}
}

// State returns what has been heard so far.
func (a *Analyzer) State() model.Music {
	bpm := 0.0
	if a.period > 0 {
		bpm = math.Round(600/a.period) / 10
	}
	m := model.Music{
		Listening: true, BPM: bpm, Level: round2(a.level), Bass: round2(a.bassLevel),
		Section: a.section, Beats: a.beats,
		Bright: round2(a.bright), Rough: round2(a.rough), Pulse: round2(a.pulse),
		BeatPos: math.Max(0, a.beatPos(a.now())),
	}
	a.rhythmState(&m)
	return m
}

func (a *Analyzer) now() float64 { return float64(a.hops) / a.hopRate }

// BeatPosAhead tells where the beat grid will be ahead seconds after the last
// samples written, in beats; -1 before the tempo is known.
func (a *Analyzer) BeatPosAhead(ahead float64) float64 { return a.beatPos(a.now() + ahead) }

func (a *Analyzer) frame(x []float32) {
	a.hops++
	var sumAll, sumLow float64
	for _, v := range x {
		s := float64(v)
		a.low1 += a.lowA * (s - a.low1)
		a.low2 += a.lowA * (a.low1 - a.low2)
		sumAll += s * s
		sumLow += a.low2 * a.low2
	}
	n := float64(len(x))
	all, low := toDB(sumAll/n), toDB(sumLow/n)

	flux := a.onset(x, all < silenceDB)
	a.track()
	if !a.ducked { // the music coming back after a sound would pass for a drop
		a.energy(all, low)
		a.classify()
	}
	if a.onHop != nil {
		a.onHop(Hop{At: a.now(), Flux: flux, Bass: low, Loud: all, Ducked: a.ducked})
	}
}

// onset measures how much the spectrum rises from one frame to the next (spectral
// flux): every new note or hit makes it jump. The flux of the low bins alone marks
// the kicks, even under a sustained bassline that hides them in the plain energy.
func (a *Analyzer) onset(x []float32, silent bool) float64 {
	copy(a.ring, a.ring[len(x):])
	for i, v := range x {
		a.ring[window-len(x)+i] = float64(v)
	}
	for i := range window {
		a.re[i], a.im[i] = a.ring[i]*a.hann[i], 0
	}
	fft(a.re, a.im)
	var full, low float64
	var sumMag, sumHigh, logMid, sumMid float64
	for k := 1; k <= window/2; k++ {
		mag := math.Hypot(a.re[k], a.im[k])
		sumMag += mag
		if k >= brightBin {
			sumHigh += mag
		}
		if k >= roughFrom && k < roughTo {
			logMid += math.Log(mag + 1e-9)
			sumMid += mag
		}
		m := math.Log1p(100 * mag)
		a.diff[k] = 0
		if d := m - a.prevMag[k]; d > 0 {
			a.diff[k] = d
			full += d
			if k < kickBins {
				low += d
			}
		}
		a.prevMag[k] = m
	}
	if silent {
		full, low = 0, 0
	} else if sumMag > 0 {
		const k = 0.004 // about 6 s
		a.bright += k * (sumHigh/sumMag - a.bright)
		n := float64(roughTo - roughFrom)
		flat := math.Exp(logMid/n) / (sumMid/n + 1e-12)     // 1 for noise, near 0 for clean tones
		a.rough += k * (clamp01((flat-0.72)/0.2) - a.rough) // dance music reads about 0.75
	}
	a.flux[a.fluxPos] = full
	a.kick[a.fluxPos] = low
	a.fluxPos = (a.fluxPos + 1) % len(a.flux)

	// A kick is a rise of the low bins well above their recent average, at its peak.
	mean, sd := meanStd(a.kick)
	rising := low >= a.prevKick
	a.prevKick = low
	peak := 0.0
	for _, v := range a.kick {
		peak = math.Max(peak, v)
	}
	// Noise and hats leak into the low bins too: a kick also has to stand out
	// against the strongest kicks of the last seconds.
	// A kick rises in the low bins much more than in the mids: a snare or a noise
	// burst rises everywhere alike.
	var mid float64
	for k := snareNoiseFrom; k < snareNoise; k++ {
		mid += a.diff[k]
	}
	lowHeavy := low/float64(kickBins-1) > 1.5*mid/float64(snareNoise-snareNoiseFrom)
	kickHit := rising && lowHeavy && low > mean+1.5*sd && low > 0.3*peak && low > 0.5 && a.now()-a.lastOnset > 0.18
	if kickHit {
		a.prevOnset, a.lastOnset = a.lastOnset, a.now()
		a.alignBeat(a.now())
		if a.period == 0 && a.hint > 0 { // the tempo is published: no need to wait for it
			a.period = 60 / a.hint
			a.nextBeat = a.lastOnset + a.period
		}
		a.rhythm.kicks++
		a.hit(instKick, a.now())
	}
	a.bands(func(k int) float64 { return a.diff[k] }, silent, kickHit)

	a.sinceTempo++
	if a.sinceTempo >= int(a.hopRate/2) && a.hops > max(int64(len(a.flux)/2), a.tempoFrom) {
		a.sinceTempo = 0
		a.estimateTempo()
	}
	return full
}

// estimateTempo finds the beat period from the repetition of the attacks. A true
// beat also lines up two and four beats later, which a dotted rhythm does not: that is
// what tells 126 BPM from 100 or 168. The evidence adds up over the track, so that a
// break or a fill does not change the tempo.
func (a *Analyzer) estimateTempo() {
	n := len(a.flux)
	series := make([]float64, n)
	mean, sd := meanStd(a.flux)
	if sd == 0 {
		return
	}
	for i := range n {
		series[i] = (a.flux[(a.fluxPos+i)%n] - mean) / sd
	}
	minLag := int(a.hopRate * 60 / maxBPM)
	maxLag := int(a.hopRate*60/minBPM) + 1
	ac := make([]float64, min(n, 4*maxLag+3))
	for lag := minLag - 1; lag < len(ac); lag++ {
		ac[lag] = autocorr(series, lag)
	}
	around := func(lag, reach int) float64 { // the period is seldom a whole number of hops
		best := math.Inf(-1)
		for l := lag - reach; l <= min(lag+reach, len(ac)-1); l++ {
			best = math.Max(best, ac[l])
		}
		return best
	}
	if a.tempo == nil {
		a.tempo = make([]float64, maxLag+2)
	}
	a.estimates++
	k := math.Max(1/float64(a.estimates), 0.5/tempoMemory)
	for lag := minLag; lag <= maxLag; lag++ {
		a.tempo[lag] += k * (ac[lag] + around(2*lag, 1) + around(4*lag, 2) - a.tempo[lag])
	}

	best, bestScore := 0, 0.0
	weighed := func(lag int) float64 {
		bpm := 60 * a.hopRate / float64(lag)
		// Dance music sits around 120-130: favour it to avoid half or double tempo.
		center, width := 125.0, 0.6
		if a.hint > 0 { // the tempo of the track is known: stick to it
			center, width = a.hint, 0.2
		}
		return a.tempo[lag] * math.Exp(-0.5*math.Pow(math.Log2(bpm/center)/width, 2))
	}
	for lag := minLag; lag <= maxLag; lag++ {
		if w := weighed(lag); w > bestScore {
			best, bestScore = lag, w
		}
	}
	if best == 0 {
		return
	}
	lag := float64(best)
	if best > minLag && best < maxLag { // parabolic refinement
		y0, y1, y2 := ac[best-1], ac[best], ac[best+1]
		if d := y0 - 2*y1 + y2; d < 0 {
			lag += math.Max(-1, math.Min(1, 0.5*(y0-y2)/d))
		}
	}
	period := lag / a.hopRate
	switch {
	case a.period == 0:
		a.period = period
		a.nextBeat = a.lastOnset + period
	case math.Abs(period-a.period)/a.period < 0.04:
		a.period = 0.8*a.period + 0.2*period
		a.candidate, a.confirms = 0, 0
	case a.candidate != 0 && math.Abs(period-a.candidate)/a.candidate < 0.04:
		a.confirms++
		if a.confirms >= 3 { // the new tempo held for 2 s: the track changed
			a.period = period
			a.candidate, a.confirms = 0, 0
		}
	default:
		a.candidate, a.confirms = period, 1
	}
}

// NewTrack forgets the rhythm of the track before. Its tempo is kept until a few
// seconds of the new one were heard.
func (a *Analyzer) NewTrack() {
	a.tempo, a.estimates = nil, 0
	clear(a.flux)
	a.tempoFrom = a.hops + int64(len(a.flux)*5/8)
}

// alignBeat pulls the beat clock towards a kick heard close to where a beat was due.
func (a *Analyzer) alignBeat(t float64) {
	if a.period == 0 {
		return
	}
	prev := a.nextBeat - a.period
	for _, due := range []float64{prev, a.nextBeat} {
		if d := t - due; math.Abs(d) < 0.25*a.period {
			a.nextBeat += 0.35 * d
			return
		}
	}
}

func (a *Analyzer) track() {
	if a.period == 0 {
		return
	}
	t := a.now()
	if a.nextBeat < t-2*a.period { // lost: restart from the last kick
		a.nextBeat = a.lastOnset + a.period
		for a.nextBeat < t {
			a.nextBeat += a.period
		}
	}
	for t >= a.nextBeat {
		a.beats++
		// Was there a kick on the previous beat? Asked one beat late so that a kick
		// landing just after the beat is counted.
		prev := a.nextBeat - a.period
		hit := 0.0
		if math.Abs(a.lastOnset-prev) < 0.1 || math.Abs(a.prevOnset-prev) < 0.1 {
			hit = 1
		}
		a.pulse += 0.08 * (hit - a.pulse)
		a.nextBeat += a.period
		a.onBeat()
	}
}

// energy compares the current loudness with the last 40 s of the track, and
// with absolute levels so that a quiet room never reads as "full". The release is
// slow so the value holds between two kicks.
func (a *Analyzer) energy(all, low float64) {
	a.loud = smooth(a.loud, all, 0.1, 0.012)
	a.bass = smooth(a.bass, low, 0.1, 0.012)
	a.bassFast = smooth(a.bassFast, low, 0.6, 0.05)
	a.slam()

	if a.hops%int64(a.histEvery) == 0 && a.loud >= silenceDB { // silence would make any music look loud
		a.loudHist[a.histPos] = a.loud
		a.bassHist[a.histPos] = a.bass
		a.histPos = (a.histPos + 1) % len(a.loudHist)
		if a.histFilled < len(a.loudHist) {
			a.histFilled++
		}
		a.measureGap()
	}
	if a.loud >= silenceDB {
		if a.ceiling == 0 || a.loud > a.ceiling {
			a.ceiling = a.loud
		} else {
			a.ceiling -= ceilingFall / a.hopRate // the volume may have been turned down
		}
	}
	a.absLevel = clamp01((a.loud + 45 - a.offset()) / 30) // -45 dBFS quiet .. -15 dBFS loud
	if a.loud < silenceDB {
		a.level, a.bassLevel, a.absLevel = 0, 0, 0
		return
	}
	a.relLevel = relative(a.loud, a.loudHist[:a.histFilled])
	a.relBass = relative(a.bass, a.bassHist[:a.histFilled])
	a.level = 0.6*a.absLevel + 0.4*a.relLevel
	a.bassLevel = 0.6*clamp01((a.bass+50-a.offset())/30) + 0.4*a.relBass
}

// classify names the part of the track the way a DJ hears it:
//   - calme: silence or very quiet music;
//   - montee: the music goes on but the kick is gone (break, build-up);
//   - drop: the kick comes back after a build-up, or the energy jumps; it lasts
//     dropSeconds, then the track settles into its groove;
//   - groove: the kick is there.
//
// Some inertia keeps the lights from flickering between two looks; only the drop
// is allowed to land at once, on the kick.
func (a *Analyzer) classify() {
	t := a.now()
	// A kick comes with real bass: the light hits of a break do not count.
	kick := a.lastOnset > 0 && t-a.lastOnset < 1.2 && a.bassLevel >= 0.3 && !a.inBreak()
	var want string
	switch {
	case a.loud < silenceDB || a.absLevel < 0.12:
		want = model.SectionCalm
	case a.slamAt > 0 && t-a.slamAt < 0.05:
		want = model.SectionDrop // the full bass is back: the drop, at once
	case !kick && (a.bassLevel < 0.5 || a.inBreak()):
		want = model.SectionBuild // the music goes on without its kick
	case a.section == model.SectionDrop && t-a.sectionSince < dropSeconds:
		want = model.SectionDrop
	case a.section != model.SectionDrop && a.histFilled > 100 && a.relLevel > 0.92 && a.relBass > 0.92 && a.bassGap < 4:
		want = model.SectionDrop
	default:
		want = model.SectionGroove
	}
	if want == a.section {
		a.pending = ""
		return
	}
	if want != a.pending {
		a.pending, a.pendingSince = want, t
	}
	hold, minStay := 1.0, 2.0
	switch {
	case a.slamAt > 0 && t-a.slamAt < 0.05:
		hold, minStay = 0, 0
	case want == model.SectionDrop:
		hold, minStay = 0.1, 0
	}
	if t-a.pendingSince >= hold && t-a.sectionSince >= minStay {
		prev := a.section
		a.section, a.sectionSince, a.pending = want, t, ""
		a.onSection(prev, want)
	}
}

// ceilingFall is how fast, in dB per second, the loudest parts are forgotten.
const ceilingFall = 0.04

// inBreak tells that the bass has been well below that of the full parts for some
// seconds. Right after a drop those seconds still count the break before it.
func (a *Analyzer) inBreak() bool {
	return a.peakGap >= slamGap && (a.slamAt == 0 || a.now()-a.slamAt > peakRecent*peakSeconds+1)
}

// gapSeconds is how far back the bass gap before a drop is measured.
const gapSeconds = 8

// measureGap compares the bass of the last seconds with the strongest of the
// track (its upper decile over levelSeconds), at 10 Hz.
func (a *Analyzer) measureGap() {
	n := a.histFilled
	if n < 50 {
		a.bassRef, a.bassGap = 0, 0
		return
	}
	sorted := append([]float64(nil), a.bassHist[:n]...)
	sort.Float64s(sorted)
	a.bassRef = sorted[n*9/10]
	recent := min(n, gapSeconds*10)
	var sum float64
	for i := 1; i <= recent; i++ {
		sum += a.bassHist[mod(a.histPos-i, len(a.bassHist))]
	}
	a.bassGap = math.Max(0, a.bassRef-sum/float64(recent))
}

// slam spots the moment the full bass comes back after a gap: the drop itself,
// heard within a few hundredths of a second. The kicks are compared with the
// kicks of the full parts of the track, peak against peak.
func (a *Analyzer) slam() {
	a.peak = math.Max(a.peak, a.bassFast)
	t := a.now()
	if a.peakRef != 0 && (a.slamAt == 0 || t-a.slamAt >= gapSeconds) && // one drop per gap
		a.peakGap >= slamGap && a.bassFast >= a.peakRef-math.Min(slamUnder, slamShare*a.peakGap) {
		a.slamAt = t
		a.slams++
	}
	if a.hops%int64(a.hopRate*peakSeconds) != 0 {
		return
	}
	if a.peak > silenceDB { // a pause is not a gap in the music
		a.peaks = append(a.peaks, a.peak)
		if len(a.peaks) > peakCount {
			a.peaks = a.peaks[1:]
		}
	}
	a.peak = -120
	if len(a.peaks) < 4*peakRecent {
		return
	}
	sorted := append([]float64(nil), a.peaks...)
	sort.Float64s(sorted)
	a.peakRef = sorted[len(sorted)*85/100]
	var sum float64
	for _, v := range a.peaks[len(a.peaks)-peakRecent:] {
		sum += v
	}
	a.peakGap = a.peakRef - sum/peakRecent
}

const (
	peakSeconds = 0.5 // holds at least one kick
	peakCount   = 150 // 75 s: a long break must not make the full parts forgotten
	peakRecent  = 6   // 3 s

	slamGap = 5.0 // dB the kicks of the last seconds sit below those of the full parts
	// The first kick of a drop is caught while it still rises: the wider the gap,
	// the surer it is the drop, and the sooner it can be told.
	slamShare = 0.45
	slamUnder = 6.0 // dB
)

func relative(v float64, hist []float64) float64 {
	if len(hist) < 20 {
		return 0.5
	}
	sorted := append([]float64(nil), hist...)
	sort.Float64s(sorted)
	lo := sorted[len(sorted)/10]
	hi := sorted[len(sorted)*9/10]
	if hi-lo < 6 {
		mid := (hi + lo) / 2
		lo, hi = mid-3, mid+3
	}
	return clamp01((v - lo) / (hi - lo))
}

func smooth(prev, v, attack, release float64) float64 {
	if v > prev {
		return prev + attack*(v-prev)
	}
	return prev + release*(v-prev)
}

func meanStd(xs []float64) (float64, float64) {
	var s, s2 float64
	for _, v := range xs {
		s += v
		s2 += v * v
	}
	n := float64(len(xs))
	m := s / n
	return m, math.Sqrt(math.Max(0, s2/n-m*m))
}

func toDB(power float64) float64 { return 10 * math.Log10(power+1e-12) }

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func autocorr(series []float64, lag int) float64 {
	var s float64
	for i := lag; i < len(series); i++ {
		s += series[i] * series[i-lag]
	}
	return s / float64(len(series)-lag)
}

// fft is an in-place radix-2 transform; len(re) must be a power of two.
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		ang := -2 * math.Pi / float64(size)
		wr, wi := math.Cos(ang), math.Sin(ang)
		for start := 0; start < n; start += size {
			cr, ci := 1.0, 0.0
			for k := 0; k < size/2; k++ {
				a, b := start+k, start+k+size/2
				tr := re[b]*cr - im[b]*ci
				ti := re[b]*ci + im[b]*cr
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a], im[a] = re[a]+tr, im[a]+ti
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
}

// BassDebug exposes the drop detector's levels, for offline tuning.
func (a *Analyzer) BassDebug() (fast, ref, gap float64) { return a.bassFast, a.peakRef, a.peakGap }
