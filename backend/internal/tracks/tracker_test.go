package tracks

import (
	"math"
	"math/rand/v2"
	"testing"

	"lumieres/backend/internal/audio"
	"lumieres/backend/internal/model"
)

const hopTime = 512.0 / 48000

// song plays a made-up track: full, a break without bass, then a drop at 60 s.
type song struct{ hits []float64 }

func newSong(seed uint64) song {
	r := rand.New(rand.NewPCG(seed, 1))
	var s song
	for t := 0.1; t < 120; t += 0.1 + 0.4*r.Float64() {
		s.hits = append(s.hits, t)
	}
	return s
}

func (s song) hop(at, pos float64) audio.Hop {
	h := audio.Hop{At: at, Bass: -30, Loud: -25}
	if pos > 40 && pos < 60 {
		h.Bass, h.Loud = -45, -30
	}
	for _, t := range s.hits {
		if d := pos - t; d >= 0 && d < 0.03 {
			h.Flux = 100 * (1 - d/0.03)
		}
	}
	return h
}

// play feeds the tracker as the server does. off(pos) is how wrong the player's reading is.
func play(tr *Tracker, id string, s song, clock *float64, from, to float64, r *rand.Rand, each func(clock, pos float64)) {
	next := *clock
	start := *clock - from
	for {
		pos := *clock - start
		if pos >= to {
			return
		}
		tr.Hop(s.hop(*clock, pos))
		if *clock >= next {
			next += 1
			tr.Reading(id, id, 120, pos+0.08*(r.Float64()-0.5), *clock, true)
		}
		if each != nil {
			each(*clock, pos)
		}
		*clock += hopTime
	}
}

func TestSecondPlayIsKnownAhead(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	dir := t.TempDir()
	tr := New(dir)
	clock := 3.0
	one, two := newSong(1), newSong(2)
	play(tr, "one", one, &clock, 0, 120, r, func(c, _ float64) {
		if _, _, exact, _ := tr.Position(c); exact {
			t.Fatal("a track never heard cannot be known")
		}
	})
	play(tr, "two", two, &clock, 0, 50, r, nil)
	tr.Reset()
	tr.Wait()

	// Another day, joined in the middle, the frames falling elsewhere.
	tr = New(dir)
	clock = 7.0042
	worst, seen := 0.0, false
	play(tr, "one", one, &clock, 20, 100, r, func(c, pos float64) {
		got, st, exact, ok := tr.Position(c)
		if pos > 28 && (!ok || !exact) {
			t.Fatalf("not recognised at %.1f s", pos)
		}
		if exact {
			worst = math.Max(worst, math.Abs(got-pos))
			if len(st.Drops) != 1 || math.Abs(st.Drops[0]-60) > 0.05 {
				t.Fatalf("drops %v, want 60", st.Drops)
			}
			if s, _ := st.At(50); s.Kind != model.SectionBuild {
				t.Fatalf("section at 50 s: %+v", s)
			}
			seen = true
		}
	})
	if !seen || worst > 0.015 {
		t.Errorf("position off by %.3f s", worst)
	}
}

func TestSeekIsFollowed(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	tr := New(t.TempDir())
	clock, s := 0.0, newSong(5)
	play(tr, "one", s, &clock, 0, 30, r, nil)
	play(tr, "one", s, &clock, 70, 80, r, nil)
	if pos, _, _, ok := tr.Position(clock); !ok || math.Abs(pos-80) > 0.1 {
		t.Errorf("position %.2f after a seek, want 80", pos)
	}
	tr.Reading("", "", 0, 0, clock, false)
	if _, _, _, ok := tr.Position(clock); ok {
		t.Error("still a position once stopped")
	}
}

// Only the middle of the track was heard: past it, nothing is claimed to be known.
func TestOnlyWhatWasHeardIsKnown(t *testing.T) {
	r := rand.New(rand.NewPCG(6, 7))
	tr := New(t.TempDir())
	clock, s := 0.0, newSong(8)
	play(tr, "one", s, &clock, 10, 70, r, nil)
	play(tr, "two", newSong(9), &clock, 0, 45, r, nil)
	play(tr, "one", s, &clock, 40, 110, r, func(c, pos float64) {
		_, _, exact, _ := tr.Position(c)
		if want := pos > 48 && pos < 68; want && !exact || pos > 72 && exact {
			t.Fatalf("known %v at %.1f s", exact, pos)
		}
	})
}
