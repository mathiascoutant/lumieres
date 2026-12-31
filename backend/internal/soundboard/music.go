package soundboard

import (
	"context"
	"fmt"
	"log"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	// duckRatio is what is left of the music's volume under a sound.
	duckRatio = 0.15

	fadeDown = 500 * time.Millisecond
	fadeUp   = 4 * time.Second
	fadeQuit = 300 * time.Millisecond // the server is stopping: no time to be gentle
	fadeStep = 50 * time.Millisecond
	setTime  = 25 * time.Millisecond // of which Spotify takes this to change its volume
)

// players are asked in this order; only the one actually playing is touched.
var players = []string{"Spotify", "Music"}

// volumeScript returns the volume of the player when it is playing, else nothing.
const volumeScript = `if application "%[1]s" is running then
	tell application "%[1]s"
		if player state is playing then return sound volume as string
	end tell
end if
return ""`

// fadeScript slides the volume to %[2]d. %[3]d steps are for the whole way, %[4]d
// volume points: a fade resumed halfway takes half the time. When %[5]d is not
// negative, a volume away from it was changed by hand, and is left alone.
const fadeScript = `if application "%[1]s" is running then
	tell application "%[1]s"
		set v to sound volume
		set goal to %[2]d
		set gap to goal - v
		if gap < 0 then set gap to -gap
		set expected to %[5]d
		if expected < 0 or (v ≥ expected - 2 and v ≤ expected + 2) then
			set n to round (%[3]d * gap / %[4]d) rounding up
			repeat with i from 1 to n
				set sound volume to round (v + (goal - v) * i / n)
				delay %.3[6]f
			end repeat
			set sound volume to goal
		end if
	end tell
end if`

// music lowers the Mac's music player under a sound, then gives it its volume back.
// Its methods block for the time of the fade, which ends early with the context: a
// fade cut halfway is resumed from where it is. Not safe for concurrent use.
type music struct {
	app    string // the player held low, "" when the music is untouched
	volume int    // its volume before the sound
	low    bool   // the fade down went to its end, or nothing played
	last   int    // volume last given back

	run func(ctx context.Context, script string) (string, error) // swappable for the tests
}

func newMusic() *music { return &music{run: osascript, last: -1} }

// lower fades the music down. It returns at once when nothing plays.
func (m *music) lower(ctx context.Context) {
	if m.low {
		return
	}
	if m.app == "" && !m.find(ctx) {
		m.low = ctx.Err() == nil // silence is low enough: no need to look again for a restart
		return
	}
	if m.fade(ctx, m.ducked(), fadeDown, -1) {
		m.low = true
	}
}

// raise fades the music back up to its volume from before.
func (m *music) raise(ctx context.Context, length time.Duration) {
	if m.app == "" {
		m.low = false
		return
	}
	expected := -1
	if m.low {
		expected = m.ducked()
	}
	m.low = false
	if m.fade(ctx, m.volume, length, expected) {
		m.app, m.last = "", m.volume
	}
}

// find looks for the player playing and remembers its volume.
func (m *music) find(ctx context.Context) bool {
	for _, app := range players {
		out, err := m.run(ctx, fmt.Sprintf(volumeScript, app))
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("son : %s ne répond pas : %v", app, err)
			}
			continue
		}
		volume, err := strconv.Atoi(strings.TrimSpace(out))
		if err != nil {
			continue // not playing
		}
		// Spotify may read back one less than it was set to: without this, the
		// music would lose a little volume at every sound.
		if volume == m.last-1 {
			volume = m.last
		}
		m.app, m.volume = app, volume
		return true
	}
	return false
}

// fade reports whether it is over, as opposed to cut by the context. It tries twice:
// a player left quiet for the rest of the evening is worse than a short wait.
func (m *music) fade(ctx context.Context, goal int, length time.Duration, expected int) bool {
	way := max(1, m.volume-m.ducked())
	script := fmt.Sprintf(fadeScript, m.app, goal, int(length/fadeStep), way, expected, (fadeStep - setTime).Seconds())
	for range 2 {
		_, err := m.run(ctx, script)
		if ctx.Err() != nil {
			return false
		}
		if err == nil {
			return true
		}
		log.Printf("son : %s ne répond pas : %v", m.app, err)
	}
	return true
}

func (m *music) ducked() int { return int(math.Round(float64(m.volume) * duckRatio)) }

func osascript(ctx context.Context, script string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).Output()
	return string(out), err
}
