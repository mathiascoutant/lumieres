package soundboard

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSpotify understands the two scripts sent to the player. Its fades take the
// time of `slow`, and stop halfway when cut.
type fakeSpotify struct {
	mu      sync.Mutex
	playing bool
	volume  int
	slow    time.Duration
	events  []string
}

var goalLine = regexp.MustCompile(`set goal to (\d+)`)

func (f *fakeSpotify) run(ctx context.Context, script string) (string, error) {
	if !strings.Contains(script, `"Spotify"`) {
		return "", nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	m := goalLine.FindStringSubmatch(script)
	if m == nil {
		if !f.playing {
			return "", nil
		}
		return strconv.Itoa(f.volume) + "\n", nil
	}
	goal, _ := strconv.Atoi(m[1])
	f.mu.Unlock()
	select {
	case <-ctx.Done():
		f.mu.Lock()
		f.volume = (f.volume + goal) / 2
		return "", ctx.Err()
	case <-time.After(f.slow):
	}
	f.mu.Lock()
	f.volume = goal
	f.events = append(f.events, fmt.Sprintf("volume %d", goal))
	return "", nil
}

func (f *fakeSpotify) expect(t *testing.T, volume int, events ...string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.volume != volume || fmt.Sprint(f.events) != fmt.Sprint(events) {
		t.Fatalf("volume %d %v, attendu %d %v", f.volume, f.events, volume, events)
	}
}

// board returns a player whose sounds last until end is called.
func board(f *fakeSpotify) (p *Player, end func(id string)) {
	var mu sync.Mutex
	ends := map[string]chan struct{}{}
	finish := func(id string) {
		mu.Lock()
		defer mu.Unlock()
		if c := ends[id]; c != nil {
			close(c)
			delete(ends, id)
		}
	}
	p = New(func() {})
	p.music.run = f.run
	p.start = func(s Sound) (func() error, func(), error) {
		c := make(chan struct{})
		mu.Lock()
		ends[s.ID] = c
		mu.Unlock()
		f.mu.Lock()
		f.events = append(f.events, "son "+s.ID)
		f.mu.Unlock()
		return func() error { <-c; return nil }, func() { finish(s.ID) }, nil
	}
	return p, finish
}

// settle waits for the fades to be over, with the sound id playing ("" for none).
func settle(t *testing.T, p *Player, id string) {
	t.Helper()
	for range 400 {
		p.mu.Lock()
		busy, cur := p.busy, p.cur
		p.mu.Unlock()
		if !busy && ((cur == nil && id == "") || (cur != nil && cur.sound.ID == id)) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("toujours pas %q", id)
}

func TestMusicFadesThenSoundThenMusicIsBack(t *testing.T) {
	f := &fakeSpotify{playing: true, volume: 80}
	p, end := board(f)
	p.Play(Sound{ID: "a"})
	settle(t, p, "a")
	f.expect(t, 12, "volume 12", "son a")
	end("a")
	settle(t, p, "")
	f.expect(t, 80, "volume 12", "son a", "volume 80")
}

func TestWithoutMusicTheSoundPlaysAlone(t *testing.T) {
	f := &fakeSpotify{playing: false, volume: 80}
	p, end := board(f)
	p.Play(Sound{ID: "a"})
	settle(t, p, "a")
	end("a")
	settle(t, p, "")
	f.expect(t, 80, "son a")
}

func TestSoundReplacesAnotherWithoutMovingTheMusic(t *testing.T) {
	f := &fakeSpotify{playing: true, volume: 80}
	p, end := board(f)
	p.Play(Sound{ID: "a"})
	settle(t, p, "a")
	p.Play(Sound{ID: "b"})
	settle(t, p, "b")
	end("b")
	settle(t, p, "")
	f.expect(t, 80, "volume 12", "son a", "son b", "volume 80")
}

func TestStopDuringTheFadeNeverPlaysTheSound(t *testing.T) {
	f := &fakeSpotify{playing: true, volume: 80, slow: 100 * time.Millisecond}
	p, _ := board(f)
	p.Play(Sound{ID: "a"})
	time.Sleep(30 * time.Millisecond)
	if st := p.Status(); st == nil || st.ElapsedMs != 0 {
		t.Fatalf("%+v pendant le fondu", st)
	}
	p.Stop()
	settle(t, p, "")
	f.expect(t, 80, "volume 80")
}

// A sound asked for while the music comes back must not take the volume of the
// moment for the one to give back.
func TestSoundDuringTheFadeUpKeepsTheVolume(t *testing.T) {
	f := &fakeSpotify{playing: true, volume: 80, slow: 100 * time.Millisecond}
	p, end := board(f)
	p.Play(Sound{ID: "a"})
	settle(t, p, "a")
	end("a")
	time.Sleep(30 * time.Millisecond)
	p.Play(Sound{ID: "b"})
	settle(t, p, "b")
	end("b")
	settle(t, p, "")
	f.expect(t, 80, "volume 12", "son a", "volume 12", "son b", "volume 80")
}

func TestCloseGivesTheMusicBack(t *testing.T) {
	for _, wait := range []time.Duration{10 * time.Millisecond, 150 * time.Millisecond} { // during the fade, then the sound
		f := &fakeSpotify{playing: true, volume: 80, slow: 50 * time.Millisecond}
		p, _ := board(f)
		p.Play(Sound{ID: "a"})
		time.Sleep(wait)
		p.Close()
		if f.volume != 80 {
			t.Fatalf("volume %d après l'arrêt", f.volume)
		}
		p.Play(Sound{ID: "b"})
		if p.Status() != nil {
			t.Fatal("un son démarre après l'arrêt")
		}
	}
}

// Spotify may read back one less than what it was set to.
func TestVolumeDoesNotDrift(t *testing.T) {
	f := &fakeSpotify{playing: true, volume: 80}
	p, end := board(f)
	for range 5 {
		p.Play(Sound{ID: "a"})
		settle(t, p, "a")
		end("a")
		settle(t, p, "")
		if f.volume != 80 {
			t.Fatalf("volume %d", f.volume)
		}
		f.volume--
	}
}

// The fake does not read AppleScript: the real scripts must at least compile.
func TestScriptsCompile(t *testing.T) {
	if _, err := exec.LookPath("osacompile"); err != nil {
		t.Skip("macOS seulement")
	}
	var scripts []string
	m := newMusic()
	m.run = func(_ context.Context, script string) (string, error) {
		if strings.Contains(script, `"Spotify"`) {
			return "", nil // may not be installed
		}
		scripts = append(scripts, script)
		return "80", nil
	}
	m.lower(t.Context())
	m.raise(t.Context(), fadeUp)
	if len(scripts) != 3 {
		t.Fatalf("%d scripts, attendu 3", len(scripts))
	}
	for _, script := range scripts {
		out, err := exec.Command("osacompile", "-o", filepath.Join(t.TempDir(), "s.scpt"), "-e", script).CombinedOutput()
		if err != nil {
			t.Fatalf("%s\n%s", out, script)
		}
	}
}

// The sound file goes on in silence: the music must not wait for its end.
func TestMusicIsBackBeforeTheEndOfTheFile(t *testing.T) {
	f := &fakeSpotify{playing: true, volume: 80}
	p, end := board(f)
	p.Play(Sound{ID: "a", DurationMs: 50})
	settle(t, p, "a")
	settle(t, p, "")
	f.expect(t, 80, "volume 12", "son a", "volume 80")
	end("a") // the end of the process changes nothing more
	time.Sleep(20 * time.Millisecond)
	f.expect(t, 80, "volume 12", "son a", "volume 80")
}

func TestHeardLength(t *testing.T) {
	const second = analysisRate
	pcm := make([]int16, 5*second)
	for i := second / 2; i < 2*second; i++ {
		pcm[i] = int16(8000 * math.Sin(float64(i)))
	}
	for i := 2 * second; i < 3*second; i++ { // a tail 40 dB lower
		pcm[i] = int16(80 * math.Sin(float64(i)))
	}
	if ms := heardMs(pcm); ms != 2000 {
		t.Errorf("%d ms, attendu 2000", ms)
	}
	if ms := heardMs(make([]int16, second)); ms != 0 {
		t.Errorf("silence : %d ms, attendu 0", ms)
	}
}

func TestSamePressRestartsTheSound(t *testing.T) {
	f := &fakeSpotify{playing: true, volume: 80, slow: 50 * time.Millisecond}
	p, end := board(f)
	a := Sound{ID: "a", DurationMs: 300}
	p.Play(a)
	time.Sleep(10 * time.Millisecond)
	p.Play(a) // during the fade: nothing to restart yet
	settle(t, p, "a")
	f.expect(t, 12, "volume 12", "son a")
	time.Sleep(200 * time.Millisecond)
	p.Play(a)
	settle(t, p, "a")
	time.Sleep(200 * time.Millisecond) // past the end of the first run
	if st := p.Status(); st == nil || st.ElapsedMs < 150 || st.ElapsedMs > 290 {
		t.Fatalf("%+v, attendu environ 200 ms du deuxième passage", st)
	}
	f.expect(t, 12, "volume 12", "son a", "son a")
	settle(t, p, "")
	f.expect(t, 80, "volume 12", "son a", "son a", "volume 80")
	end("a")
}

// Music started after a sound played alone is still lowered under the next one.
func TestMusicStartedBetweenTwoSounds(t *testing.T) {
	f := &fakeSpotify{playing: false, volume: 80}
	p, end := board(f)
	p.Play(Sound{ID: "a"})
	settle(t, p, "a")
	end("a")
	settle(t, p, "")
	f.playing = true
	p.Play(Sound{ID: "b"})
	settle(t, p, "b")
	f.expect(t, 12, "son a", "volume 12", "son b")
}
