package audio

import (
	"math"
	"testing"
	"time"

	"lumieres/backend/internal/model"
)

// A speaker that plays 400 ms late: what is heard now must wait for the sound.
func TestLightsWaitForALateSpeaker(t *testing.T) {
	now := time.Now()
	l := &Listener{playing: func() bool { return true }, lastSound: now, latency: 0.4, analyzer: NewAnalyzer(rate), lastData: now, source: model.MusicSourceSpotify}
	for i := 100; i >= 0; i-- { // a drop heard 200 ms ago
		m := model.Music{}
		if i <= 20 {
			m.Slams = 1
		}
		l.heard = append(l.heard, moment{now.Add(-time.Duration(i) * 10 * time.Millisecond), m})
	}
	if l.Music().Slams != 0 {
		t.Error("the drop is shown before the speakers play it")
	}
	l.latency = 0.05
	if l.Music().Slams != 1 {
		t.Error("the drop is held back although the speakers played it")
	}
	if got := l.Lead(); math.Abs(got) > 1e-9 {
		t.Errorf("lead %v", got)
	}
	ms := 120
	if l.SetLead(&ms); l.Lead() != 0.12 {
		t.Errorf("the lead chosen is not followed: %v", l.Lead())
	}
}
