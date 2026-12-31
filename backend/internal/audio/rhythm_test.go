package audio

import (
	"math"
	"math/rand"
	"testing"

	"lumieres/backend/internal/model"
)

// groove synthesises a rock-steady bar: kick on 1 and 3 (and the "and" of 3),
// snare on 2 and 4, closed hats on every eighth. The first bar starts at t=0.
func groove(seconds, bpm float64, rng *rand.Rand) []float32 {
	n := int(seconds * rate)
	out := make([]float32, n)
	beat := 60 / bpm
	sixteenth := beat / 4
	kicks := map[int]bool{0: true, 8: true, 10: true}
	snares := map[int]bool{4: true, 12: true}
	var n1, n2, n3 float64 // white noise, differentiated thrice: only highs are left
	for i := range n {
		t := float64(i) / rate
		w := rng.Float64()*2 - 1
		high := w - 3*n1 + 3*n2 - n3
		n3, n2, n1 = n2, n1, w
		slot := int(t/sixteenth) % 16
		pos := math.Mod(t, sixteenth)
		var v float64
		if kicks[slot] {
			v += 0.9 * math.Exp(-pos*18) * math.Sin(2*math.Pi*(55+90*math.Exp(-pos*40))*pos)
		}
		if snares[slot] {
			v += 0.5*math.Exp(-pos*25)*(rng.Float64()*2-1) + 0.4*math.Exp(-pos*30)*math.Sin(2*math.Pi*200*pos)
		}
		if slot%2 == 0 {
			// Hats: high noise only (a crude high-pass of white noise).
			v += 0.05 * math.Exp(-pos*90) * high
		}
		v += 0.04 * math.Sin(2*math.Pi*330*t)
		out[i] = float32(v)
	}
	return out
}

func TestRhythmLearnsTheBar(t *testing.T) {
	a := NewAnalyzer(rate)
	feed(a, groove(40, 120, rand.New(rand.NewSource(3))))
	m := a.State()
	if math.Abs(m.BPM-120) > 2 {
		t.Fatalf("tempo %v", m.BPM)
	}
	if m.Snares < 20 || m.Kicks < 20 || m.Hats < 40 {
		t.Fatalf("hits kick %d snare %d hats %d", m.Kicks, m.Snares, m.Hats)
	}
	// The bar may be read from beat 1 or beat 3 (both look alike without a drop):
	// check the pattern up to that half-bar shift.
	k, s := m.Pattern[0], m.Pattern[1]
	shift := 0
	if s[4] < 0.5 && s[0] > 0.5 {
		shift = 8
	}
	at := func(p [16]float64, slot int) float64 { return p[(slot+shift)%16] }
	if at(s, 4) < 0.6 || at(s, 12) < 0.6 || at(s, 0) > 0.3 || at(s, 8) > 0.3 {
		t.Errorf("snare pattern %.2f", s)
	}
	if at(k, 0) < 0.6 || at(k, 8) < 0.6 || at(k, 4) > 0.3 {
		t.Errorf("kick pattern %.2f", k)
	}
	if h := m.Pattern[2]; h[2] < 0.5 || h[6] < 0.5 || h[3] > 0.3 {
		t.Errorf("hat pattern %.2f", h)
	}
}

func TestDropIsExpectedOnAPhraseBoundary(t *testing.T) {
	a := NewAnalyzer(rate)
	rng := rand.New(rand.NewSource(5))
	feed(a, track(16, 128, true, 0.5, rng))
	feed(a, track(6, 128, false, 0.5, rng)) // build-up: the kick stops
	m := a.State()
	if m.Section != model.SectionBuild {
		t.Fatalf("section %s", m.Section)
	}
	if m.DropBeat < 0 || m.DropBeat < m.BuildStart+8 || (m.DropBeat-m.PhraseStart)%16 != 0 {
		t.Fatalf("drop expected on beat %d (build from %d, phrase from %d)", m.DropBeat, m.BuildStart, m.PhraseStart)
	}
}
