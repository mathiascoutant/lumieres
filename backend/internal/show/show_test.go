package show

import (
	"math"
	"testing"
	"time"

	"lumieres/backend/internal/model"
	"lumieres/backend/internal/tracks"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		genres []string
		bpm    float64
		want   string
	}{
		{[]string{"Dance", "Dance"}, 128, model.StyleTechno},
		{[]string{"Dance"}, 118, model.StyleHouse},
		{[]string{"Rock", "Metal"}, 0, model.StyleMetal},
		{[]string{"Hard rock", "Rock", "Hard Rock", "Metal"}, 0, model.StyleRock},
		{[]string{"Chanson française", "Variété française"}, 0, model.StyleVariete},
		{[]string{"Pop", "Chanson française"}, 0, model.StyleVariete},
		{[]string{"Hip-hop/Rap", "Rap/Hip Hop"}, 0, model.StyleRap},
		{[]string{"Pop"}, 0, model.StylePop},
		{[]string{"Techno/House"}, 0, model.StyleTechno},
		{nil, 0, ""},
	}
	for _, c := range cases {
		if got := Classify(c.genres, c.bpm); got != c.want {
			t.Errorf("Classify(%v, %v) = %q, want %q", c.genres, c.bpm, got, c.want)
		}
	}
}

func TestResolverPrefersTrackThenHoldsTheGuess(t *testing.T) {
	var r Resolver
	now := time.Unix(0, 0)
	np := model.NowPlaying{Playing: true, Genres: []string{"Metal"}}
	if st, from := r.Resolve(now, "", np, model.Music{}); st != model.StyleMetal || from != FromTrack {
		t.Fatalf("track: %s %s", st, from)
	}
	if st, from := r.Resolve(now, model.StylePop, np, model.Music{}); st != model.StylePop || from != FromChosen {
		t.Fatalf("forced: %s %s", st, from)
	}
	house := model.Music{Listening: true, Level: 0.7, BPM: 120, Pulse: 0.9}
	if st, _ := r.Resolve(now, "", model.NowPlaying{}, house); st != model.StyleMetal {
		t.Fatalf("a fresh guess must hold before replacing the style, got %s", st)
	}
	if st, from := r.Resolve(now.Add(13*time.Second), "", model.NowPlaying{}, house); st != model.StyleHouse || from != FromSound {
		t.Fatalf("held guess: %s %s", st, from)
	}
}

func fixtures() []model.Fixture {
	rgb := func(id string, x float64) model.Fixture {
		return model.Fixture{ID: id, Category: model.CatPar, Address: 1, Placement: model.Placement{X: x}, Channels: []model.Channel{
			{Key: "red", Type: model.ChRed}, {Key: "green", Type: model.ChGreen}, {Key: "blue", Type: model.ChBlue}}}
	}
	return []model.Fixture{
		rgb("p2", 1), rgb("p1", -1),
		{ID: "strobe", Category: model.CatStrobe, Channels: []model.Channel{{Key: "speed", Type: model.ChSpeed}, {Key: "dimmer", Type: model.ChDimmer}}},
		{ID: "fog", Category: model.CatFog, Channels: []model.Channel{{Key: "fog", Type: model.ChFog}}},
		{ID: "laser", Category: model.CatLaser, Channels: []model.Channel{{Key: "dimmer", Type: model.ChDimmer}, {Key: "library", Type: model.ChPattern}}},
		{ID: "fly", Category: model.CatOther, Channels: []model.Channel{
			{Key: "dimmer", Type: model.ChDimmer},
			{Key: "color", Type: model.ChColor, Ranges: []model.Range{{From: 6, To: 20, Label: "Red"}, {From: 81, To: 95, Label: "Red Blue"}, {From: 36, To: 50, Label: "Blue"}, {From: 201, To: 215, Label: "Red Green Blue White"}}},
			{Key: "mode", Type: model.ChMode, Ranges: []model.Range{{From: 10, To: 19, Label: "Program 1 (slow - fast)"}, {From: 170, To: 179, Label: "Program 17 (slow - fast)"}}},
		}},
	}
}

// fourOnTheFloor is a learnt rhythm: kick on every beat, snare on 2 and 4.
func fourOnTheFloor() (p [3][16]float64) {
	for _, sl := range []int{0, 4, 8, 12} {
		p[0][sl] = 1
	}
	p[1][4], p[1][12] = 1, 1
	return p
}

// music is what the analysis says at beat position pos, at 120 BPM.
func music(section string, pos float64) model.Music {
	return model.Music{Listening: true, BPM: 120, Beats: int64(pos), BeatPos: pos, Section: section, Level: 0.8,
		Pattern: fourOnTheFloor(), PhraseStart: 0, DropBeat: -1, BuildStart: -1}
}

// run plays the show for the given beats at 120 BPM in one section.
func run(s *Show, section string, beats int, start time.Time) (model.Look, time.Time) {
	var look model.Look
	now := start
	base := s.pos
	for k := 0; k < beats*20; k++ { // 40 Hz, half a second per beat
		look = s.Look(fixtures(), music(section, base+float64(k)/20), Cues{}, now)
		now = now.Add(25 * time.Millisecond)
	}
	return look, now
}

func TestShowNeverUsesTheFogMachine(t *testing.T) {
	for _, st := range Styles {
		s := New()
		s.SetStyle(st.ID, st.Defaults)
		now := time.Unix(0, 0)
		for _, sec := range []string{model.SectionCalm, model.SectionGroove, model.SectionBuild, model.SectionDrop} {
			var look model.Look
			look, now = run(s, sec, 8, now)
			if _, ok := look["fog"]; ok {
				t.Fatalf("%s/%s: the fog machine is driven", st.ID, sec)
			}
		}
	}
}

func TestStrobeFiresOnTheDropOnly(t *testing.T) {
	s := New()
	s.SetStyle(model.StyleTechno, Styles[0].Defaults)
	look, now := run(s, model.SectionGroove, 8, time.Unix(0, 0))
	if look["strobe"]["dimmer"] != 0 {
		t.Fatalf("strobe on during the groove: %v", look["strobe"])
	}
	look, _ = run(s, model.SectionDrop, 2, now)
	if look["strobe"]["dimmer"] == 0 || look["strobe"]["speed"] == 0 {
		t.Fatalf("strobe off when the drop lands: %v", look["strobe"])
	}
	if v := look["fly"]["mode"]; v < 170 || v > 179 {
		t.Fatalf("superfly white strobe program not picked on the drop: %d", v)
	}

	calm := New()
	calm.SetStyle(model.StyleVariete, Styles[6].Defaults)
	look, _ = run(calm, model.SectionDrop, 4, time.Unix(0, 0))
	if look["strobe"]["dimmer"] != 0 {
		t.Fatalf("variété must not strobe: %v", look["strobe"])
	}
}

func TestWheelColourFollowsThePalette(t *testing.T) {
	s := New()
	s.SetStyle(model.StyleTechno, model.Ambiance{Colors: []string{"rouge"}, Intensity: 1, Speed: 1})
	look, _ := run(s, model.SectionGroove, 2, time.Unix(0, 0))
	if v := look["fly"]["color"]; v < 6 || v > 20 {
		t.Fatalf("red asked, superfly colour %d", v)
	}
	if look["p1"]["red"] != 255 || look["p1"]["blue"] != 0 {
		t.Fatalf("par not red: %v", look["p1"])
	}
}

func TestWheelLightsTwoColoursThenAllOnTheDrop(t *testing.T) {
	s := New()
	s.SetStyle(model.StyleTechno, model.Ambiance{Colors: []string{"rouge", "bleu"}, Intensity: 1, Speed: 1})
	look, _ := run(s, model.SectionGroove, 2, time.Unix(0, 0))
	if v := look["fly"]["color"]; v < 81 || v > 95 {
		t.Fatalf("red and blue asked, superfly colour %d", v)
	}
	all := false
	for i := 0; i < 8; i++ {
		look, _ = run(s, model.SectionDrop, 1+i%4, time.Unix(0, 0).Add(time.Duration(i+1)*time.Hour))
		all = all || look["fly"]["color"] >= 201 && look["fly"]["color"] <= 215
	}
	if !all {
		t.Fatal("the drop never lit every LED of the superfly")
	}
}

func TestLaserFollowsItsAmount(t *testing.T) {
	s := New()
	s.SetStyle(model.StyleRock, model.Ambiance{Colors: []string{"rouge"}, Intensity: 1, Laser: 0, Speed: 1})
	look, _ := run(s, model.SectionDrop, 2, time.Unix(0, 0))
	if look["laser"]["dimmer"] != 0 {
		t.Fatalf("laser at 0 must stay off: %v", look["laser"])
	}
	s.SetStyle(model.StyleRock, model.Ambiance{Colors: []string{"rouge"}, Intensity: 1, Laser: 1, Speed: 1})
	look, _ = run(s, model.SectionDrop, 2, time.Unix(0, 0).Add(time.Hour))
	if look["laser"]["dimmer"] != 255 {
		t.Fatalf("laser full: %v", look["laser"])
	}
}

func TestKickFiresOnTheBeatItself(t *testing.T) {
	s := New()
	s.SetStyle(model.StyleTechno, Styles[0].Defaults)
	now := time.Unix(0, 0)
	s.Look(fixtures(), music(model.SectionGroove, 3.9), Cues{}, now)
	before := s.hits[kick]
	at := now.Add(25 * time.Millisecond)
	s.Look(fixtures(), music(model.SectionGroove, 4.0), Cues{}, at)
	if !s.hits[kick].Equal(at) || s.hits[kick].Equal(before) {
		t.Fatalf("the kick of beat 4 was not fired when the grid reached it")
	}
}

// lyricsDropAt are the parts of a track whose voice stops at the given second.
func lyricsDropAt(sec float64) []Part {
	return []Part{{Start: 0, End: sec, Kind: PartSung}, {Start: sec, End: sec + 30, Kind: PartInstrumental}}
}

// approach plays the show at 120 BPM from beat `from` to `to`, the lyrics saying
// the voice stops at dropSec, with the given bass gap.
func approach(s *Show, from, to, dropSec, gap float64, section string, now time.Time) (model.Look, time.Time) {
	var look model.Look
	for pos := from; pos <= to+1e-9; pos += 0.05 {
		m := music(section, pos)
		m.BassGap = gap
		cues := Cues{}
		if dropSec > 0 {
			cues = Cues{Known: true, Pos: pos / 2, Parts: lyricsDropAt(dropSec)}
		}
		look = s.Look(fixtures(), m, cues, now)
		now = now.Add(25 * time.Millisecond)
	}
	return look, now
}

func TestDropIsPlayedOnTheExpectedBeat(t *testing.T) {
	s := New()
	s.SetStyle(model.StyleTechno, Styles[0].Defaults)
	// The voice stops at 16 s = beat 32; the analysis only hears a groove.
	look, now := approach(s, 0, 31.5, 16, 10, model.SectionGroove, time.Unix(0, 0))
	if look["p1"]["dimmer"] != 0 || look["laser"]["dimmer"] != 0 {
		t.Fatalf("the beat before the drop should be dark: par %v laser %v", look["p1"], look["laser"])
	}
	if s.next.Label != "Drop" || s.next.In > 0.3 {
		t.Fatalf("the app should be told the drop comes: %+v", s.next)
	}
	// Not heard: it is played anyway, cueGrace (0.16 beat) after the lyrics' moment.
	approach(s, 31.55, 32.3, 16, 10, model.SectionGroove, now)
	if s.section != model.SectionDrop || math.Abs(s.sectionStart-32.16) > 0.06 {
		t.Fatalf("the drop was not played on beat 32: %s from %v", s.section, s.sectionStart)
	}
	// It is held a little, then the show follows what it hears.
	approach(s, 32.35, 37, 16, 10, model.SectionBuild, now)
	if s.section != model.SectionBuild {
		t.Fatalf("after the hold the show follows the analysis, section %s", s.section)
	}
}

func TestBassComingBackEarlyIsNotTheDrop(t *testing.T) {
	s := New()
	// The lyrics place the drop at 16 s (beat 32); the bass comes back at beat 20:
	// that is the build-up.
	_, now := approach(s, 0, 20, 16, 10, model.SectionBuild, time.Unix(0, 0))
	m := music(model.SectionBuild, 20.05)
	m.BassGap, m.Slams = 10, 1
	s.Look(fixtures(), m, Cues{Known: true, Pos: 10.025, Parts: lyricsDropAt(16)}, now)
	if s.section == model.SectionDrop {
		t.Fatal("the bass of the build-up was taken for the drop")
	}
	// Heard a little before the lyrics say: it lands at once.
	m = music(model.SectionBuild, 31.5)
	m.BassGap, m.Slams = 10, 2
	s.Look(fixtures(), m, Cues{Known: true, Pos: 15.75, Parts: lyricsDropAt(16)}, now.Add(6*time.Second))
	if s.section != model.SectionDrop {
		t.Fatal("the drop heard just before the lyrics said did not land")
	}
}

func TestHeardDropLandsAtOnce(t *testing.T) {
	s := New()
	_, now := run(s, model.SectionBuild, 8, time.Unix(0, 0))
	m := music(model.SectionBuild, s.pos+0.05)
	m.Slams = 1
	s.Look(fixtures(), m, Cues{}, now)
	if s.section != model.SectionDrop {
		t.Fatalf("a drop heard must land at once, section %s", s.section)
	}
}

func TestStructureFromLyrics(t *testing.T) {
	var lines []model.LyricLine
	add := func(t0 float64, texts ...string) {
		for i, tx := range texts {
			lines = append(lines, model.LyricLine{T: t0 + 3*float64(i), Text: tx})
		}
	}
	add(10, "first verse line", "another verse line", "third one")
	add(19, "we are the chorus", "singing it loud")
	add(50, "second verse", "more words")
	add(56, "we are the chorus", "singing it loud")
	parts, starts := Structure(lines, 90)
	if len(starts) != 9 {
		t.Fatalf("starts %v", starts)
	}
	kinds := []string{}
	for _, p := range parts {
		kinds = append(kinds, p.Kind)
	}
	want := []string{PartInstrumental, PartSung, PartChorus, PartInstrumental, PartSung, PartChorus, PartInstrumental}
	if len(kinds) != len(want) {
		t.Fatalf("parts %+v", parts)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("parts %+v", parts)
		}
	}
	if parts[3].Start > 27 || parts[3].End != 50 {
		t.Fatalf("instrumental after the chorus: %+v", parts[3])
	}
}

func TestBlackoutOnlyBeforeBigDrops(t *testing.T) {
	dark := func(amb model.Ambiance, dropSec, gap float64) bool {
		s := New()
		s.SetStyle(model.StyleTechno, amb)
		look, _ := approach(s, 0, 31.6, dropSec, gap, model.SectionBuild, time.Unix(0, 0))
		return look["p1"]["dimmer"] == 0 && look["laser"]["dimmer"] == 0
	}
	techno := Styles[0].Defaults
	if !dark(techno, 16, 10) {
		t.Error("no blackout before a big drop placed by the lyrics")
	}
	if dark(techno, 16, 3) {
		t.Error("blackout before a short pause: the bass was hardly gone")
	}
	if dark(techno, 0, 10) {
		t.Error("blackout with no lyrics: the drop is not sure")
	}
	off := techno
	off.DropBlackout = no
	if dark(off, 16, 10) {
		t.Error("blackout although the ambiance turns it off")
	}
}

func TestBlackoutLastsAboutASecond(t *testing.T) {
	for _, c := range []struct{ bpm, beats float64 }{{128, 2}, {174, 3}, {80, 1}} {
		if got := blackoutBeats(60 / c.bpm); got != c.beats {
			t.Errorf("%v BPM: blackout of %v beats, want %v", c.bpm, got, c.beats)
		}
	}
	// At 120 BPM: dark from beat 30 (1 s before the drop at 32), not before.
	s := New()
	look, _ := approach(s, 0, 29.8, 16, 10, model.SectionBuild, time.Unix(0, 0))
	if look["p1"]["dimmer"] == 0 {
		t.Error("dark too early")
	}
	look, _ = approach(s, 29.85, 30.2, 16, 10, model.SectionBuild, time.Unix(100, 0))
	if look["p1"]["dimmer"] != 0 || look["laser"]["dimmer"] != 0 {
		t.Error("not dark a second before the drop")
	}
}

// A track heard before: its drop at 16 s (beat 32) is played on its very moment,
// dark before, and the bass heard then does not play it a second time.
func TestKnownDropLandsOnItsMoment(t *testing.T) {
	s := New()
	s.SetStyle(model.StyleTechno, Styles[0].Defaults)
	now := time.Unix(0, 0)
	landed, landings := -1.0, 0
	for k := 0; k <= 40*20; k++ { // 40 Hz, 20 s
		pos := float64(k) / 40
		m := music(model.SectionGroove, 2*pos) // the analysis hears nothing special
		if pos >= 16.03 {
			m.Slams = 1
		}
		cues := Cues{Exact: true, Pos: pos, Drops: []float64{16}, Sections: []tracks.Section{
			{Start: 0, End: 8, Kind: model.SectionGroove}, {Start: 8, End: 16, Kind: model.SectionBuild}, {Start: 16, End: 20, Kind: model.SectionDrop}}}
		before := s.dropAt
		look := s.Look(fixtures(), m, cues, now)
		if !s.dropAt.Equal(before) {
			landed, landings = pos, landings+1
		}
		if pos > 15.1 && pos < 15.95 && look["p1"]["dimmer"] != 0 {
			t.Fatalf("not dark at %.2f s, just before the drop", pos)
		}
		if pos == 10 && (s.section != model.SectionBuild || s.next.Label != "Drop" || math.Abs(s.next.In-6) > 0.01) {
			t.Fatalf("at 10 s: section %s, next %+v", s.section, s.next)
		}
		now = now.Add(25 * time.Millisecond)
	}
	if landings != 1 || math.Abs(landed-16) > 0.0126 {
		t.Fatalf("drop played %d times, at %.3f s, want once at 16", landings, landed)
	}
}

func TestKnownChorusFlashes(t *testing.T) {
	s := New()
	now := time.Unix(0, 0)
	for k := 0; k <= 40*12; k++ {
		pos := float64(k) / 40
		s.Look(fixtures(), music(model.SectionGroove, 2*pos), Cues{Exact: true, Pos: pos, Lifts: []float64{10}}, now)
		if pos == 5 && s.next.Label != "Refrain" {
			t.Fatalf("the chorus is not announced: %+v", s.next)
		}
		now = now.Add(25 * time.Millisecond)
	}
	if at := s.accent.Sub(time.Unix(0, 0)).Seconds(); math.Abs(at-10) > 0.0126 {
		t.Fatalf("flash at %.3f s, want 10", at)
	}
}
