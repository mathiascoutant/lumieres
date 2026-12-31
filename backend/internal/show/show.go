package show

import (
	"math"
	"sort"
	"strings"
	"time"

	"lumieres/backend/internal/model"
)

// Instruments of model.Music.Pattern.
const (
	kick = iota
	snare
	hat
)

// patternFire is how often a sixteenth must have been hit for the show to fire
// on it by itself, without waiting to hear it.
const patternFire = 0.65

// Upcoming tells the app what the show expects next.
type Upcoming struct {
	Label string  `json:"label"`
	In    float64 `json:"in"` // seconds
}

// Show composes the looks of the automatic show, one per engine tick. It is not
// safe for concurrent use: the engine calls it under its own lock.
type Show struct {
	amb model.Ambiance
	st  Style

	last      time.Time
	pos       float64 // beats, continuous
	beat      int64   // last whole beat taken
	slot      int64   // last sixteenth taken
	kicksSeen int64

	section      string
	sectionStart float64 // beat the section started on

	// The next drop known from the lyrics, timed on the track's own clock: the
	// beat grid heard before a drop is not to be trusted (the build-up has no
	// steady kick to lock on).
	cuePos  float64 // where the track is, seconds (with the light lead)
	cueT    float64 // the drop's time in the track, -1 when none
	cueBig  bool    // it comes after a long bass gap: countdown and blackout
	cueDone bool    // it has landed (or was heard first)

	dropAt    time.Time // when the drop being played landed
	slamsSeen int64
	maxGap    float64 // widest bass gap since the last drop: tells a big drop from a short pause

	colorStep, motifStep, chase int
	kicks                       int // kicks fired: the drop changes colour on each
	hits                        [3]time.Time
	accent                      time.Time // start of a chorus
	pendingStep                 bool      // a sung line started: move the colour on the next beat
	part, line                  int       // last part and sung line seen
	chorus                      bool
	lift                        float64 // position of the last chorus known by heart

	next Upcoming
}

func New() *Show {
	st := Styles[0]
	return &Show{st: st, amb: st.Defaults, part: -1, line: -1, cueT: -1, lift: -1}
}

// SetStyle changes the style and its ambiance; the show goes on from where it is.
func (s *Show) SetStyle(id string, amb model.Ambiance) {
	st, ok := StyleByID(id)
	if !ok {
		st = Styles[0]
	}
	s.st, s.amb = st, Normalize(amb, st.Defaults)
}

// Style returns the style being shown.
func (s *Show) Style() string { return s.st.ID }

// Next returns what the show expects next.
func (s *Show) Next() Upcoming { return s.next }

// Look computes the look of every fixture at now. The fog machine is never used:
// the show may run indoors.
func (s *Show) Look(fixtures []model.Fixture, m model.Music, cues Cues, now time.Time) model.Look {
	heard := m.Listening && m.BPM > 0
	period := 0.5
	if heard {
		period = 60 / m.BPM
	}
	s.advance(m, heard, period, now)
	s.follow(m, cues, period, now)
	s.lookAhead(cues, period)

	f := frame{s: s, now: now, period: period, level: m.Level, phase: s.pos - math.Floor(s.pos)}
	if !m.Listening {
		f.level = 0.7
	}
	f.inSection = s.pos - s.sectionStart
	f.toDrop = math.Inf(1)
	if s.section == model.SectionBuild && s.cueAhead() {
		f.toDrop = (s.cueT - s.cuePos) / period
	}

	look := model.Look{}
	var pars []model.Fixture
	for _, fx := range fixtures {
		switch {
		case fx.Category == model.CatFog || hasType(fx, model.ChFog):
		case fx.Category == model.CatLaser:
			look[fx.ID] = f.laser()
		case hasType(fx, model.ChRed) && hasType(fx, model.ChGreen) && hasType(fx, model.ChBlue):
			pars = append(pars, fx)
		case fx.Category == model.CatStrobe:
			look[fx.ID] = f.strobe(fx)
		case channelOfType(fx, model.ChColor) != nil:
			look[fx.ID] = f.wheel(fx)
		}
	}
	sort.SliceStable(pars, func(i, j int) bool {
		if pars[i].Placement.X != pars[j].Placement.X {
			return pars[i].Placement.X < pars[j].Placement.X
		}
		return pars[i].Address < pars[j].Address
	})
	for i, fx := range pars {
		look[fx.ID] = f.par(i, len(pars))
	}
	return look
}

// advance moves the beat position: from the grid heard (already ahead by the
// light lead), or from its own clock when nothing is heard. It fires the hits
// the rhythm is known to play, on the sixteenth itself, and the kicks heard
// off the pattern.
func (s *Show) advance(m model.Music, heard bool, period float64, now time.Time) {
	dt := 0.0
	if !s.last.IsZero() {
		dt = math.Min(now.Sub(s.last).Seconds(), 0.1)
	}
	s.last = now
	pos := s.pos + dt/period
	if heard {
		pos = m.BeatPos
		switch {
		case pos < s.pos-1 || pos > s.pos+8: // the analysis started again: follow it
			s.beat, s.slot = int64(math.Floor(pos)), int64(math.Floor(pos*4))
		case pos < s.pos:
			pos = s.pos // the grid was pulled back a little: wait for it
		}
	}
	s.pos = pos

	for b := int64(math.Floor(pos)); s.beat < b; {
		s.beat++
		s.onBeat(m)
	}
	for sl := int64(math.Floor(pos * 4)); s.slot < sl; {
		s.slot++
		inBar := mod(int(s.slot)-4*m.Downbeat, 16)
		for inst := range 3 {
			p := m.Pattern[inst][inBar]
			if !heard && inst == kick && inBar%4 == 0 {
				p = 1 // nothing heard: four on the floor
			}
			if p >= patternFire {
				s.fire(inst, now)
			}
		}
	}
	// Kicks heard where the pattern did not expect one.
	if m.Kicks != s.kicksSeen {
		if m.Kicks > s.kicksSeen && now.Sub(s.hits[kick]) > 120*time.Millisecond {
			s.fire(kick, now)
		}
		s.kicksSeen = m.Kicks
	}
}

func (s *Show) onBeat(m model.Music) {
	every := int64(math.Max(2, math.Round(float64(s.st.ch.phrase)/s.amb.Speed)))
	if s.beat%every == 0 {
		s.colorStep++
	}
	if s.beat%(2*every) == 0 {
		s.motifStep++
	}
	if s.section == model.SectionDrop && mod(int(s.beat)-m.Downbeat, 4) == 0 {
		s.motifStep++ // the laser changes motif on every bar of the drop
	}
	if s.pendingStep {
		s.pendingStep = false
		s.colorStep++
	}
}

func (s *Show) fire(inst int, now time.Time) {
	s.hits[inst] = now
	if inst == kick {
		s.kicks++
		s.chase++
	}
}

// dropHold is how long, in beats, a drop is played whatever the analysis says:
// it may hear the drop a little late.
const dropHold = 4

// bigGap is the bass gap, in dB, that makes a drop big: after a break or a
// build-up rather than a short pause.
const bigGap = 7

// follow settles the part of the track to show. The drops come from two sides:
//   - the lyrics tell when the music goes on without voice: the drop is played
//     at that moment, before it is heard;
//   - the analysis hears the full bass come back after a gap, within a few
//     hundredths of a second: whichever comes first lands the drop.
func (s *Show) follow(m model.Music, cues Cues, period float64, now time.Time) {
	s.updateCue(m, cues, period, now)
	holding := !s.dropAt.IsZero() && now.Sub(s.dropAt).Seconds() < dropHold*period
	land := func() {
		if !holding {
			s.dropAt, s.maxGap = now, 0
			s.setSection(model.SectionDrop)
			holding = true
		}
	}
	if s.cueT >= 0 && !s.cueDone && s.cuePos >= s.cueT-0.0125 { // the tick closest to the moment
		switch {
		case s.cueBig && !cues.Exact && s.cuePos < s.cueT-0.0125+cueGrace:
			// Wait a little for the drop to be heard: dated lyrics may be early.
		case s.cueBig:
			s.cueDone = true
			land()
		default:
			s.cueDone = true
			if s.section != model.SectionCalm {
				s.accent = now // a short pause in the music: a flash when it comes back
				s.colorStep++
			}
		}
	}
	if m.Slams != s.slamsSeen {
		heard := m.Slams > s.slamsSeen
		s.slamsSeen = m.Slams
		// While the lyrics say the drop is still well ahead, the bass that comes
		// back is the build-up, not the drop.
		early := s.cueAhead() && s.cueT-s.cuePos > 2*period
		if heard && !early && !cues.Exact { // known by heart: no need to guess
			land()
			if s.cueT >= 0 && s.cueT-s.cuePos < dropHold*period {
				s.cueDone = true // heard before the lyrics said
			}
		} else if heard && cues.Exact && !holding && !s.cueAhead() {
			s.accent = now // a short break ends: a flash, not a drop
			s.colorStep++
		}
	}

	section := model.SectionGroove
	if m.Listening && m.Section != "" {
		section = m.Section
	}
	known, chorus := cues.section()
	if known != "" {
		section = known
	}
	switch {
	case holding:
		section = model.SectionDrop
	case s.cueAhead() && s.cueT-s.cuePos <= 16*period:
		section = model.SectionBuild // the last four bars before a big drop
	}
	s.setSection(section)

	if cues.Exact {
		s.chorus = chorus
		if i := sort.SearchFloat64s(cues.Lifts, cues.Pos+0.0125) - 1; i >= 0 && cues.Lifts[i] != s.lift {
			s.lift = cues.Lifts[i]
			if cues.Pos-s.lift < period { // not when joining the track after it
				s.accent = now
				s.colorStep++
			}
		} else if i < 0 {
			s.lift = -1
		}
	}
	// Parts known from the lyrics.
	if !cues.Known {
		s.chorus = s.chorus && cues.Exact
		return
	}
	if i := partAt(cues.Parts, cues.Pos); i != s.part {
		s.part = i
		if cues.Exact && len(cues.Lifts) > 0 {
			i = -1 // the sound tells the choruses better than the lyrics
		} else {
			s.chorus = i >= 0 && cues.Parts[i].Kind == PartChorus
		}
		if i >= 0 && s.chorus {
			s.accent = now // the chorus starts: a flash and a new colour
			s.colorStep++
		}
	}
	if s.st.ch.lineSteps {
		i := sort.SearchFloat64s(cues.Lines, cues.Pos+1e-9) - 1
		if i != s.line {
			if i > s.line && i >= 0 {
				s.pendingStep = true
			}
			s.line = i
		}
	}
}

func (s *Show) setSection(section string) {
	if section == s.section {
		return
	}
	s.section, s.sectionStart = section, s.pos
	s.colorStep++
	s.motifStep++
}

// cueGrace is how long past the moment of the lyrics the show waits for a big
// drop to be heard before playing it anyway, in seconds.
const cueGrace = 0.08

// cueAhead tells whether a big drop known from the lyrics is still to come (or
// just due).
func (s *Show) cueAhead() bool { return s.cueT >= 0 && s.cueBig && !s.cueDone }

// updateCue follows the next drop of the lyrics: the moment the music goes on
// without voice.
func (s *Show) updateCue(m model.Music, cues Cues, period float64, now time.Time) {
	if !cues.Known && !cues.Exact {
		s.cueT = -1
		return
	}
	s.cuePos = cues.Pos
	next := -1.0
	for _, t := range cues.drops() {
		if t-cues.Pos > -0.5*period {
			next = t
			break
		}
	}
	if next < 0 || next-cues.Pos > 40 {
		s.cueT = -1
		return
	}
	if next != s.cueT {
		s.cueT, s.cueDone = next, false
	}
	// The gap measured right after a drop still counts the bass-less bars before
	// it (it is measured over 8 s).
	if s.dropAt.IsZero() || now.Sub(s.dropAt) > 8*time.Second {
		s.maxGap = math.Max(s.maxGap, m.BassGap)
	}
	if cues.Exact {
		s.cueBig = true
	} else if next-cues.Pos > (blackoutBeats(period)+1)*period { // settled before the blackout starts
		s.cueBig = m.Listening && s.maxGap >= bigGap
	}
}

// lookAhead tells the app what comes next.
func (s *Show) lookAhead(cues Cues, period float64) {
	s.next = Upcoming{}
	if s.cueAhead() {
		s.next = Upcoming{Label: "Drop", In: math.Max(0, s.cueT-s.cuePos)}
		return
	}
	if cues.Exact {
		if i := sort.SearchFloat64s(cues.Lifts, cues.Pos); i < len(cues.Lifts) && cues.Lifts[i]-cues.Pos < 60 {
			s.next = Upcoming{Label: "Refrain", In: cues.Lifts[i] - cues.Pos}
			return
		}
	}
	if !cues.Known || !s.st.ch.lineSteps {
		return
	}
	for i := nextPart(cues.Parts, cues.Pos); i >= 0 && i < len(cues.Parts); i++ {
		if p := cues.Parts[i]; p.Kind == PartChorus {
			if p.Start-cues.Pos < 60 {
				s.next = Upcoming{Label: "Refrain", In: p.Start - cues.Pos}
			}
			return
		}
	}
}

type frame struct {
	s         *Show
	now       time.Time
	period    float64
	phase     float64 // 0 on the beat, 1 on the next
	inSection float64 // beats since the section started
	toDrop    float64 // beats left before the expected drop, +Inf when none
	level     float64
}

func (f frame) color(offset int) Color {
	cs := f.s.amb.Colors
	return colorByID(cs[((f.s.colorStep+offset)%len(cs)+len(cs))%len(cs)])
}

// env is 1 when the instrument hits and fades over decay beats.
func (f frame) env(inst int, decay float64) float64 {
	t := f.s.hits[inst]
	if t.IsZero() {
		return 0
	}
	return math.Exp(-f.now.Sub(t).Seconds() / (math.Max(decay, 0.05) * f.period))
}

// silence is the blackout just before a big drop: everything goes dark for
// about a second, in whole beats (two at 128 BPM, three at 174, one on a slow
// track), and the drop lands on full lights. Only before the drops placed by
// the lyrics: a blackout with no drop behind it would fall flat.
func (f frame) silence() bool {
	if f.s.amb.DropBlackout == nil || !*f.s.amb.DropBlackout {
		return false
	}
	return f.toDrop > -cueGrace/f.period && f.toDrop <= blackoutBeats(f.period)
}

// blackoutBeats is the length of the blackout before a drop, in beats.
func blackoutBeats(period float64) float64 {
	return math.Max(1, math.Round(1/period))
}

// landing is the first beat of the drop: everything at full.
func (f frame) landing() bool {
	return f.s.section == model.SectionDrop && !f.s.dropAt.IsZero() && f.now.Sub(f.s.dropAt).Seconds() < f.period
}

func (f frame) intensity() float64 {
	a := f.s.amb.Intensity
	if f.s.chorus {
		a = math.Min(1, a*1.2)
	}
	switch f.s.section {
	case model.SectionCalm:
		return a * (0.45 + 0.35*f.level)
	case model.SectionDrop:
		return a
	}
	return a * (0.7 + 0.3*f.level)
}

// buildDiv tells how many flashes per beat the build-up plays: it speeds up as the
// drop gets close.
func (f frame) buildDiv() float64 {
	left := f.toDrop
	if math.IsInf(left, 1) {
		left = 16 - f.inSection
	}
	switch {
	case f.s.st.ch.buildFast && left <= 4:
		return 4
	case left <= 8:
		return 2
	}
	return 1
}

// par lights the i-th of n colour fixtures, left to right.
func (f frame) par(i, n int) map[string]int {
	ch := f.s.st.ch
	in := f.intensity()
	k := f.env(kick, ch.decay)
	sn := f.env(snare, 0.25)
	white := colorByID("blanc")
	var c Color
	var level float64
	switch f.s.section {
	case model.SectionCalm:
		c = f.color(i % 2)
		breath := 0.5 + 0.5*math.Sin(2*math.Pi*(f.s.pos/8+float64(i)/float64(n)))
		level = 0.55 + 0.45*breath
	case model.SectionBuild:
		div := f.buildDiv()
		level = 0.25 + 0.75*hit(math.Mod(f.phase*div, 1), 0.3)
		c = f.color(0)
		if f.toDrop <= 8 || f.inSection >= 8 {
			if (i+int(f.s.beat))%2 == 0 {
				c = white // whiter and whiter towards the drop
			}
		}
		if f.silence() {
			level = 0
		}
	case model.SectionDrop:
		if ch.kickColor {
			c = f.color(f.s.kicks)
		} else {
			c = f.color(int(f.s.beat))
		}
		level = 0.15 + 0.85*k
		if ch.hardDrop && i%2 == f.s.kicks%2 && sn > 0.3 {
			c, level = white, 1
		}
		if f.landing() { // the drop lands: everything at full, then the colours
			c, level = white, math.Max(level, 1-0.5*f.inSection)
		}
	default: // groove
		switch ch.pattern {
		case "chase":
			hot := f.s.chase % n
			if (f.s.chase/n)%2 == 1 { // back and forth
				hot = n - 1 - hot
			}
			if i == hot {
				c, level = f.color(0), 0.45+0.55*k
			} else {
				c, level = f.color(1), 0.15
			}
		case "pulse":
			c, level = f.color(i%2), 0.35+0.65*k
		case "alternate":
			if (i+f.s.kicks)%2 == 0 {
				c, level = f.color(0), 0.5+0.5*k
			} else {
				c, level = f.color(1), 0.2
			}
		case "wave":
			w := 0.5 + 0.5*math.Cos(2*math.Pi*(f.s.pos/2-float64(i)/float64(n)))
			c, level = f.color(i/2), math.Min(1, 0.3+0.6*w+0.3*k)
		default: // solid: colour blocks that move with the bars and the sung lines
			c = f.color(i % 2)
			level = 0.8 + 0.2*math.Sin(2*math.Pi*f.s.pos/8)
		}
	}
	// The snare flashes white, as much as the style wants.
	if w := sn * ch.snareWhite; f.s.section != model.SectionCalm && w > 0.05 && !f.silence() {
		c = mix(c, white, w)
		level = math.Max(level, w)
	}
	if a := f.accent(); a > 0 && !f.silence() {
		c, level = mix(c, white, a), math.Max(level, a)
	}
	out := map[string]int{}
	for j, key := range []string{model.ChRed, model.ChGreen, model.ChBlue, model.ChWhite, model.ChAmber, model.ChUV} {
		out[key] = int(math.Round(c.rgb[j]))
	}
	out[model.ChDimmer] = byteOf(in * level)
	return out
}

// accent is the flash that opens a chorus.
func (f frame) accent() float64 {
	if f.s.accent.IsZero() || f.s.st.ID == model.StyleVariete {
		return 0
	}
	return math.Exp(-f.now.Sub(f.s.accent).Seconds() / (0.5 * f.period))
}

// strobe drives a strobe unit: it fires when the drop lands, on the snares of a
// hard drop, and at the very end of a build-up, as much as the ambiance allows.
func (f frame) strobe(fx model.Fixture) map[string]int {
	amount := f.s.amb.Strobe
	rate, dim := 0.0, 0.0
	switch f.s.section {
	case model.SectionDrop:
		burst := math.Round(amount * 16) // up to four bars of strobe when the drop lands
		phraseStart := amount >= 0.5 && mod(int(f.s.beat), 16) < 2
		if f.inSection < burst || phraseStart || (f.landing() && amount >= 0.2) {
			rate, dim = 0.55+0.45*amount, 1
		} else if amount >= 0.6 && f.env(snare, 0.15) > 0.5 {
			rate, dim = 1, 1 // one burst on each snare
		}
	case model.SectionBuild:
		if amount >= 0.3 && f.toDrop <= 4 && !f.silence() {
			rate, dim = 0.4+0.6*(1-f.toDrop/4), 0.7
		}
	}
	if a := f.accent(); amount >= 0.3 && a > 0.5 && !f.silence() {
		rate, dim = 1, 1
	}
	out := map[string]int{}
	for _, key := range keysOfType(fx, model.ChSpeed, model.ChStrobe) {
		out[key] = byteOf(rate)
	}
	out[model.ChDimmer] = byteOf(dim * f.s.amb.Intensity)
	return out
}

// wheel drives a fixture choosing its colour from a list (Cameo Superfly…): the
// values come from the ranges published for its channels.
func (f frame) wheel(fx model.Fixture) map[string]int {
	out := map[string]int{}
	ch := f.s.st.ch
	in := f.intensity()
	c := f.color(0)
	if f.s.section == model.SectionDrop {
		c = f.color(f.s.kicks)
	}
	if colorCh := channelOfType(fx, model.ChColor); colorCh != nil {
		// One LED alone is a quarter of the fixture: two colours of the palette light
		// more of its beams, and the drop takes them all.
		for _, leds := range []string{f.leds(c), wheelNames[c.ID]} {
			if v, ok := rangeValue(*colorCh, func(label string) bool { return sameWords(label, leds) }, 0.5); ok {
				out[colorCh.Key] = v
				break
			}
		}
	}
	dim := in * (0.6 + 0.4*f.env(kick, ch.decay))
	if f.s.section == model.SectionCalm {
		dim = in * 0.6
	}
	if f.landing() {
		dim = 1
	}
	if f.silence() {
		dim = 0
	}
	out[model.ChDimmer] = byteOf(dim)
	// LED strobe: on the drop, and rising through the end of the build-up.
	strobe := 0.0
	switch {
	case f.s.section == model.SectionDrop && f.s.amb.Strobe >= 0.4 && f.inSection < math.Round(8*f.s.amb.Strobe):
		// Only as the drop lands: strobing all along, the fixture is dark most of the time.
		strobe = 0.5 + 0.5*f.s.amb.Strobe
	case f.s.section == model.SectionBuild && f.s.amb.Strobe >= 0.2 && f.toDrop <= 8 && !f.silence():
		strobe = math.Min(1, 1-(f.toDrop-1)/8)
	}
	if c := channelOfType(fx, model.ChStrobe); c != nil {
		out[c.Key] = 0
		if strobe > 0 {
			out[c.Key] = 6 + int(249*strobe)
		}
	}
	turn := ch.superflyTurn * f.s.amb.Speed
	switch f.s.section {
	case model.SectionCalm:
		turn *= 0.4
	case model.SectionDrop:
		turn = math.Max(turn, 0.9)
	}
	if c := channelOfType(fx, model.ChSpeed); c != nil {
		out[c.Key] = 128 + int(127*clamp(turn, 0.05, 1))
	}
	// White strobe programs: on the snares of the drop, or all along a hard one.
	if c := channelOfType(fx, model.ChMode); c != nil {
		out[c.Key] = 0
		white := f.landing() || f.s.section == model.SectionDrop && f.s.amb.Strobe >= 0.5 &&
			(f.inSection < 16 || f.env(snare, 0.3) > 0.4)
		if white {
			if v, ok := rangeValue(*c, func(l string) bool {
				return strings.EqualFold(strings.Fields(l + " x")[0], "program") && strings.Contains(l, "17")
			}, f.s.amb.Strobe); ok {
				out[c.Key] = v
			}
		}
	}
	return out
}

// allLEDs is every LED of a derby such as the Superfly.
const allLEDs = "red green blue white"

// leds tells which LEDs of a colour-wheel fixture to light around colour c.
func (f frame) leds(c Color) string {
	if len(f.s.amb.Colors) < 2 {
		return wheelNames[c.ID]
	}
	if f.s.section == model.SectionDrop && (f.landing() || f.s.kicks%2 == 0) {
		return allLEDs
	}
	seen := map[string]bool{}
	var leds []string
	for _, name := range strings.Fields(wheelNames[c.ID] + " " + wheelNames[f.color(1).ID]) {
		if !seen[name] {
			seen[name] = true
			leds = append(leds, name)
		}
	}
	return strings.Join(leds, " ")
}

// laser drives the Mac Mah MAC 3000 by its channel keys. Other lasers only get
// switched on and off.
func (f frame) laser() map[string]int {
	amount := f.s.amb.Laser
	on := amount > 0
	switch f.s.section {
	case model.SectionCalm:
		on = amount >= 0.7
	case model.SectionGroove:
		on = amount >= 0.3 || (f.s.chorus && amount >= 0.15)
	}
	if !on || f.silence() {
		return map[string]int{model.ChDimmer: 0}
	}
	ch := f.s.st.ch
	speed := f.s.amb.Speed
	motif := ch.laserMotifs[f.s.motifStep%len(ch.laserMotifs)]
	library := 64 + motif%192 // dynamic motifs
	if ch.laserStatic || f.s.section == model.SectionCalm {
		library = motif % 64 // static motifs, they only turn
	}
	turn := ch.laserTurn * speed
	if f.s.section == model.SectionCalm {
		turn *= 0.5
	}
	if f.s.section == model.SectionDrop {
		turn = math.Max(turn, 0.85)
	}
	out := map[string]int{
		model.ChDimmer: 1 + int(254*amount),
		"speed":        27 + int(100*clamp(0.4*speed, 0, 1)),
		"library":      library,
		"pattern":      2 + motif%250,
		"color":        ch.laserColor[f.s.section],
		"color_speed":  4 + int(123*clamp(0.5*speed, 0, 1)),
		"lining":       0,
		"size":         140,
		"rotation":     128 + int(127*clamp(turn, 0.05, 1)),
		"rot_h":        0,
		"rot_v":        0,
		"move_h":       64,
		"move_v":       64,
		"zoom":         64,
		"drawing":      0,
		"wave":         ch.laserWave,
	}
	switch f.s.section {
	case model.SectionBuild: // the motif swells towards the drop
		left := f.toDrop
		if math.IsInf(left, 1) {
			left = 16 - math.Min(f.inSection, 16)
		}
		out["zoom"] = 128 + int(127*clamp(1-left/16, 0, 1))
	case model.SectionDrop:
		out["size"] = 160 + int(95*f.env(kick, 0.4)) // a punch on every kick
		if f.landing() {
			out[model.ChDimmer], out["size"] = 255, 255
		}
		if ch.hardDrop {
			out["rot_h"] = 200
		}
	default:
		out["size"] = 130 + int(60*f.env(kick, 0.5))
	}
	return out
}

func hit(phase, decay float64) float64 { return math.Exp(-phase / math.Max(decay, 0.05)) }

func mix(a, b Color, t float64) Color {
	t = clamp(t, 0, 1)
	out := a
	for i := range out.rgb {
		out.rgb[i] = a.rgb[i]*(1-t) + b.rgb[i]*t
	}
	return out
}

func mod(a, n int) int { return ((a % n) + n) % n }

func hasType(fx model.Fixture, t string) bool { return channelOfType(fx, t) != nil }

func channelOfType(fx model.Fixture, t string) *model.Channel {
	for i := range fx.Channels {
		if fx.Channels[i].Type == t {
			return &fx.Channels[i]
		}
	}
	return nil
}

func keysOfType(fx model.Fixture, types ...string) []string {
	var keys []string
	for _, c := range fx.Channels {
		for _, t := range types {
			if c.Type == t {
				keys = append(keys, c.Key)
			}
		}
	}
	return keys
}

// rangeValue returns a value inside the first range whose label matches, at pos
// (0 = start, 1 = end) of the range.
func rangeValue(c model.Channel, match func(string) bool, pos float64) (int, bool) {
	for _, r := range c.Ranges {
		if match(r.Label) {
			return r.From + int(math.Round(clamp(pos, 0, 1)*float64(r.To-r.From))), true
		}
	}
	return 0, false
}

// sameWords tells whether a label names exactly the given LEDs, in any order.
func sameWords(label, want string) bool {
	a, b := strings.Fields(strings.ToLower(label)), strings.Fields(want)
	if len(a) != len(b) || len(b) == 0 {
		return false
	}
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func byteOf(v float64) int { return int(math.Round(clamp(v, 0, 1) * 255)) }
