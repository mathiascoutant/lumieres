package engine

import (
	"testing"
	"time"

	"lumieres/backend/internal/model"
)

func musicScene() model.Scene {
	step := func(id, section string, ms, red int) model.Step {
		return model.Step{ID: id, Section: section, DurationMs: ms, Looks: model.Look{"par": {"red": red}}}
	}
	return model.Scene{ID: "techno", Name: "Techno", Loop: true, BPM: 120, Steps: []model.Step{
		step("g1", model.SectionGroove, 500, 10), step("g2", model.SectionGroove, 500, 20),
		step("b1", model.SectionBuild, 250, 30),
		step("d1", model.SectionDrop, 500, 40), step("d2", model.SectionDrop, 500, 50),
	}}
}

type fakeMusic struct{ m model.Music }

func (f *fakeMusic) get() model.Music { return f.m }

func newMusicEngine(t *testing.T) (*Engine, *fakeMusic, *testClock) {
	t.Helper()
	e, now := newTest()
	e.SetFixtures([]model.Fixture{rgb("par", 1)})
	music := &fakeMusic{m: model.Music{Listening: true, BPM: 120, Level: 1, Section: model.SectionGroove}}
	e.SetMusicSource(music.get)
	e.SetScenes([]model.Scene{musicScene()})
	e.SetFollowMusic(true)
	if err := e.Play("techno", 0); err != nil {
		t.Fatal(err)
	}
	return e, music, now
}

func stepOf(e *Engine) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.play.scene.Steps[e.play.step].ID
}

func TestFollowingMusicPlaysTheSectionHeard(t *testing.T) {
	e, music, now := newMusicEngine(t)
	e.Tick()
	if got := stepOf(e); got != "g1" {
		t.Fatalf("groove heard, playing %s", got)
	}
	music.m.Section = model.SectionDrop
	e.Tick()
	if got := stepOf(e); got != "d1" {
		t.Fatalf("drop heard, playing %s", got)
	}
	// Steps one beat long move on the beat, not on the clock.
	now.add(2000)
	music.m.Beats++
	e.Tick()
	if got := stepOf(e); got != "d2" {
		t.Fatalf("after a beat, playing %s", got)
	}
	music.m.Beats++
	e.Tick()
	if got := stepOf(e); got != "d1" {
		t.Fatalf("the drop should start over, playing %s", got)
	}
	// A section the scene does not have falls back to the groove.
	music.m.Section = model.SectionCalm
	e.Tick()
	if got := stepOf(e); got != "g1" {
		t.Fatalf("calm heard without calm steps, playing %s", got)
	}
}

func TestFollowingMusicStretchesShortStepsToTheTempo(t *testing.T) {
	e, music, now := newMusicEngine(t)
	music.m.Section = model.SectionBuild
	music.m.BPM = 60 // half the scene tempo: a 250 ms step lasts 500 ms
	e.Tick()
	if got := stepOf(e); got != "b1" {
		t.Fatalf("build heard, playing %s", got)
	}
	now.add(300)
	e.Tick()
	e.mu.Lock()
	start := e.play.stepStart
	e.mu.Unlock()
	if !start.Equal(now.t.Add(-300 * time.Millisecond)) {
		t.Fatalf("the step should not have restarted after 300 ms at half tempo")
	}
}

func TestQuietMusicDimsTheLights(t *testing.T) {
	e, music, _ := newMusicEngine(t)
	music.m.Section, music.m.Level = model.SectionCalm, 0
	for range 100 {
		e.Tick()
	}
	if e.gain > 0.3 {
		t.Fatalf("silence should dim the lights, gain %.2f", e.gain)
	}
	music.m.Section, music.m.Level = model.SectionDrop, 1
	for range 100 {
		e.Tick()
	}
	if e.gain < 0.95 {
		t.Fatalf("the drop should go all out, gain %.2f", e.gain)
	}
}
