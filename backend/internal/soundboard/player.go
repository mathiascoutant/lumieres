// Package soundboard plays the user's sound shortcuts on the Mac, through the same
// output as Spotify, and keeps the music out of their way meanwhile.
package soundboard

import (
	"context"
	"log"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// Status describes the sound playing.
type Status struct {
	ID         string `json:"id"`
	ElapsedMs  int64  `json:"elapsedMs"` // 0 while the music fades
	DurationMs int    `json:"durationMs"`
}

// Sound is what the player needs to know to play a shortcut.
type Sound struct {
	ID         string
	Path       string
	DurationMs int     // how long it is heard, see Length
	Volume     float64 // 0-1
}

// playing is the sound asked for: first waiting for the music to fade, then heard.
type playing struct {
	sound Sound
	start time.Time // zero while the music fades
	stop  func()
}

// Player plays one sound at a time: a new one replaces the one playing. The music
// fades down, the sound plays, and the music fades back up.
type Player struct {
	mu       sync.Mutex
	cur      *playing
	cut      context.CancelFunc // ends the fade under way
	busy     bool               // the loop runs
	todo     bool               // cur changed since the loop looked at it
	idle     *sync.Cond
	closed   bool
	music    *music // only touched by the loop
	onChange func()

	// Swappable for the tests: starts a sound, and tells how to wait for its end
	// and how to cut it.
	start func(Sound) (wait func() error, stop func(), err error)
}

// New returns a player; onChange is called when a sound is asked for, starts or ends.
func New(onChange func()) *Player {
	p := &Player{music: newMusic(), onChange: onChange, start: afplay}
	p.idle = sync.NewCond(&p.mu)
	return p
}

func afplay(s Sound) (func() error, func(), error) {
	cmd := exec.Command("afplay", "-v", strconv.FormatFloat(s.Volume, 'f', 3, 64), s.Path)
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return cmd.Wait, func() { _ = cmd.Process.Kill() }, nil
}

// Play asks for a sound: it is heard once the music is down. The sound already playing
// starts again from its beginning.
func (p *Player) Play(s Sound) {
	p.mu.Lock()
	waiting := p.cur != nil && p.cur.sound == s && p.cur.start.IsZero()
	p.mu.Unlock()
	if waiting {
		return // pressed again during the fade: it is about to start
	}
	p.replace(&playing{sound: s})
}

// Stop cuts the sound playing, or about to, and gives the music back.
func (p *Player) Stop() { p.replace(nil) }

func (p *Player) replace(next *playing) {
	p.mu.Lock()
	if p.closed || (p.cur == nil && next == nil) {
		p.mu.Unlock()
		return
	}
	if p.cur != nil && p.cur.stop != nil {
		p.cur.stop()
	}
	p.setLocked(next)
	p.mu.Unlock()
	p.onChange()
}

// setLocked changes what should be heard and has the loop see to it.
func (p *Player) setLocked(next *playing) {
	p.cur, p.todo = next, true
	if p.cut != nil {
		p.cut()
	}
	if !p.busy {
		p.busy = true
		go p.loop()
	}
}

// loop brings the music and the sound to what was last asked for. A new order cuts
// the fade under way, so it is never kept waiting.
func (p *Player) loop() {
	for {
		p.mu.Lock()
		if !p.todo {
			p.busy = false
			p.idle.Broadcast()
			p.mu.Unlock()
			return
		}
		p.todo = false
		cur, up := p.cur, fadeUp
		if p.closed {
			up = fadeQuit
		}
		ctx, cancel := context.WithCancel(context.Background())
		p.cut = cancel
		p.mu.Unlock()

		if cur == nil {
			p.music.raise(ctx, up)
		} else {
			p.music.lower(ctx)
			p.launch(cur)
		}
		cancel()
	}
}

// launch makes the sound heard, unless something else was asked for during the fade.
func (p *Player) launch(cur *playing) {
	p.mu.Lock()
	if p.cur != cur {
		p.mu.Unlock()
		return
	}
	wait, stop, err := p.start(cur.sound)
	if err != nil {
		log.Printf("son : lecture impossible : %v", err)
		p.setLocked(nil)
		p.mu.Unlock()
		p.onChange()
		return
	}
	cur.start, cur.stop = time.Now(), stop
	p.mu.Unlock()
	p.onChange()

	// The music comes back as soon as the sound is no longer heard: the silence at
	// the end of the file, then afplay closing, would keep it waiting for seconds.
	var heard *time.Timer
	if ms := cur.sound.DurationMs; ms > 0 {
		heard = time.AfterFunc(time.Duration(ms)*time.Millisecond, func() { p.finish(cur) })
	}
	go func() {
		err := wait()
		if heard != nil {
			heard.Stop()
		}
		if p.finish(cur) && err != nil {
			log.Printf("son : %v", err)
		}
	}()
}

// finish gives the music back after a sound, unless it was cut, replaced or already
// finished.
func (p *Player) finish(cur *playing) bool {
	p.mu.Lock()
	if p.cur != cur {
		p.mu.Unlock()
		return false
	}
	p.setLocked(nil)
	p.mu.Unlock()
	p.onChange()
	return true
}

// Close cuts the sound and waits for the music to be back: a server stopped in the
// middle of a sound must not leave Spotify quiet.
func (p *Player) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	if p.cur != nil && p.cur.stop != nil {
		p.cur.stop()
	}
	p.setLocked(nil)
	for p.busy {
		p.idle.Wait()
	}
}

// Ducking tells whether the music is held low, or on its way down or up.
func (p *Player) Ducking() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cur != nil || p.busy
}

// Status returns the sound asked for, nil when none.
func (p *Player) Status() *Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cur == nil {
		return nil
	}
	st := &Status{ID: p.cur.sound.ID, DurationMs: p.cur.sound.DurationMs}
	if !p.cur.start.IsZero() {
		st.ElapsedMs = time.Since(p.cur.start).Milliseconds()
	}
	return st
}
