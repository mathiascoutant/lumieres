package audio

import (
	"math"
	"math/rand"
	"testing"

	"lumieres/backend/internal/model"
)

const rate = 44100

// track synthesises seconds of techno: a 55 Hz kick on every beat when kick is
// set, plus hats and a pad so the room is never silent.
func track(seconds, bpm float64, kick bool, gain float64, rng *rand.Rand) []float32 {
	n := int(seconds * rate)
	out := make([]float32, n)
	beat := 60 / bpm
	for i := range n {
		t := float64(i) / rate
		pos := math.Mod(t, beat)
		var v float64
		if kick {
			env := math.Exp(-pos * 18)
			v += 0.9 * env * math.Sin(2*math.Pi*(55+90*math.Exp(-pos*40))*pos)
		}
		hatPos := math.Mod(t+beat/2, beat)
		v += 0.08 * math.Exp(-hatPos*60) * (rng.Float64()*2 - 1)
		v += 0.05 * math.Sin(2*math.Pi*440*t)
		out[i] = float32(gain * v)
	}
	return out
}

func feed(a *Analyzer, samples []float32) {
	for i := 0; i < len(samples); i += 441 { // 10 ms blocks, like the microphone
		end := min(i+441, len(samples))
		a.Write(samples[i:end])
	}
}

func TestTempoOfAFourOnTheFloorTrack(t *testing.T) {
	for _, bpm := range []float64{124, 128, 140} {
		a := NewAnalyzer(rate)
		feed(a, track(15, bpm, true, 1, rand.New(rand.NewSource(1))))
		got := a.State().BPM
		if math.Abs(got-bpm) > 2 {
			t.Errorf("tempo %v heard as %v", bpm, got)
		}
	}
}

func TestBeatsAreCounted(t *testing.T) {
	a := NewAnalyzer(rate)
	feed(a, track(20, 128, true, 1, rand.New(rand.NewSource(2))))
	before := a.State().Beats
	feed(a, track(5, 128, true, 1, rand.New(rand.NewSource(3))))
	got := a.State().Beats - before
	want := int64(5 * 128 / 60)
	if got < want-1 || got > want+1 {
		t.Errorf("%d beats counted in 5 s at 128 BPM, want about %d", got, want)
	}
}

func TestSectionsFollowTheTrack(t *testing.T) {
	a := NewAnalyzer(rate)
	rng := rand.New(rand.NewSource(4))
	feed(a, track(3, 128, false, 0.0005, rng)) // almost silent room
	if s := a.State().Section; s != model.SectionCalm {
		t.Fatalf("silence read as %q", s)
	}
	feed(a, track(20, 128, true, 0.5, rng))
	if s := a.State().Section; s != model.SectionGroove {
		t.Errorf("steady kick read as %q, want %q", s, model.SectionGroove)
	}
	feed(a, track(10, 128, false, 0.5, rng)) // the kick drops out: break / build-up
	if s := a.State().Section; s != model.SectionBuild {
		t.Errorf("break without kick read as %q, want %q", s, model.SectionBuild)
	}
	feed(a, track(6, 128, true, 1, rng)) // the kick comes back, louder: the drop
	if s := a.State().Section; s != model.SectionDrop {
		t.Errorf("return of the kick read as %q, want %q", s, model.SectionDrop)
	}
	feed(a, track(8, 128, false, 0.0005, rng))
	if s := a.State().Section; s != model.SectionCalm {
		t.Errorf("end of the track read as %q", s)
	}
}
