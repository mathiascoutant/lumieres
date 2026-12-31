package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/gen2brain/malgo"

	"lumieres/backend/internal/model"
)

const micRate = 44100

const (
	// The output of the Mac is checked this often: a tap follows its rate.
	outputCheck = time.Second
	// Longer than the silence between two tracks.
	silenceAlert = 8 * time.Second
)

// Listener captures what Spotify plays, and nothing else, or the microphone when it
// is asked for. It runs the analysis on it.
type Listener struct {
	startMu sync.Mutex // one opening or closing at a time
	quit    chan struct{}

	mu        sync.Mutex
	stop      func()
	analyzer  *Analyzer
	source    string
	name      string
	err       string
	lastData  time.Time
	lastSound time.Time
	playing   func() bool
	ducked    func() bool
	sink      Sink
	hint      float64

	chosen  *int    // lead set by the user, ms
	latency float64 // seconds the output of the Mac takes to be heard
	heard   []moment
}

// Sink receives the analysis frames. Reset tells that their clock starts again.
type Sink interface {
	Hop(Hop)
	Reset()
}

// moment is what the analysis said at some point: a speaker that plays late lets the
// lights wait for the sound.
type moment struct {
	at    time.Time
	state model.Music
}

const (
	// lightTrip is the trip of a light cue to the fixtures: engine tick, Art-Net,
	// DMX frame, and the time the fixture takes.
	lightTrip = 0.05
	// hearing is how long the analysis takes to tell a kick or a drop.
	hearing = 0.03
)

// NewListener takes a function telling whether Spotify is playing, to tell a refused
// permission from a pause, and one telling whether it is held low under a sound.
// sink may be nil.
func NewListener(playing, ducked func() bool, sink Sink) *Listener {
	return &Listener{source: model.MusicSourceSpotify, playing: playing, ducked: ducked, sink: sink, latency: currentOutput().latency}
}

// SetLead sets how far ahead of the sound the lights are sent, in ms. nil works it
// out from the output of the Mac: a Bluetooth speaker plays late, and the lights then
// have to wait, with a negative lead.
func (l *Listener) SetLead(ms *int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.chosen = ms
}

// Lead returns how far ahead of the sound the lights are sent, in seconds.
func (l *Listener) Lead() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lead()
}

func (l *Listener) lead() float64 {
	if l.chosen != nil {
		return float64(*l.chosen) / 1000
	}
	return lightTrip - l.latency
}

// Clock gives the analysis clock at a given time; false when nothing is heard.
func (l *Listener) Clock(at time.Time) (float64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.analyzer == nil || time.Since(l.lastData) > time.Second {
		return 0, false
	}
	return l.analyzer.now() + at.Sub(l.lastData).Seconds(), true
}

// NewTrack tells that another track starts.
func (l *Listener) NewTrack() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.analyzer != nil {
		l.analyzer.NewTrack()
	}
}

// SetTempoHint passes the published tempo of the track to the analysis.
func (l *Listener) SetTempoHint(bpm float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hint = bpm
	if l.analyzer != nil {
		l.analyzer.SetTempoHint(bpm)
	}
}

// Start opens the input matching source. Starting again with another source
// switches input. macOS asks for a permission the first time.
func (l *Listener) Start(source string) error {
	// Apps installed before Spotify was heard directly still ask for "auto" or "mac".
	if source != model.MusicSourceMic {
		source = model.MusicSourceSpotify
	}
	l.startMu.Lock()
	defer l.startMu.Unlock()
	l.mu.Lock()
	running := l.stop != nil && l.source == source
	l.mu.Unlock()
	if running {
		return nil
	}
	l.close()
	l.mu.Lock()
	l.source = source
	l.mu.Unlock()
	out := currentOutput()
	l.setLatency(out)
	if err := l.open(source); err != nil {
		return err
	}
	if source == model.MusicSourceSpotify {
		l.quit = make(chan struct{})
		go l.followOutput(out, l.quit)
	}
	return nil
}

// open starts feeding a new analysis. Samples that come before it is in place are dropped.
func (l *Listener) open(source string) error {
	open, name := openMic, "Micro du Mac"
	if source == model.MusicSourceSpotify {
		open, name = openSpotify, "Spotify"
	}
	var analyzer *Analyzer // guarded by mu
	rate, stop, err := open(func(samples []float32) {
		ducked := l.ducked()
		l.mu.Lock()
		defer l.mu.Unlock()
		if analyzer == nil || l.analyzer != analyzer {
			return
		}
		analyzer.SetDucked(ducked)
		analyzer.Write(samples)
		l.lastData = time.Now()
		l.heard = append(l.heard, moment{l.lastData, analyzer.State()})
		if len(l.heard) > 200 {
			l.heard = append(l.heard[:0], l.heard[100:]...)
		}
		for _, v := range samples {
			if v != 0 {
				l.lastSound = l.lastData
				break
			}
		}
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil {
		l.err = err.Error()
		return err
	}
	analyzer = NewAnalyzer(float64(rate))
	analyzer.SetDirectFeed(source == model.MusicSourceSpotify)
	analyzer.SetTempoHint(l.hint)
	if l.sink != nil && source == model.MusicSourceSpotify {
		analyzer.OnHop(l.sink.Hop)
	}
	l.heard = nil
	l.stop, l.analyzer, l.name, l.err = stop, analyzer, name, ""
	l.lastData, l.lastSound = time.Now(), time.Now()
	return nil
}

// followOutput reopens Spotify when the Mac plays elsewhere, e.g. on a speaker just connected.
func (l *Listener) followOutput(out output, quit chan struct{}) {
	ticker := time.NewTicker(outputCheck)
	defer ticker.Stop()
	for {
		select {
		case <-quit:
			return
		case <-ticker.C:
		}
		l.mu.Lock()
		stalled := time.Since(l.lastData) > 2*time.Second
		l.mu.Unlock()
		now := currentOutput()
		l.setLatency(now)
		now.latency = out.latency // no need to open again for it
		if now == out && !stalled {
			continue
		}
		l.startMu.Lock()
		select {
		case <-quit: // stopped meanwhile
			l.startMu.Unlock()
			return
		default:
		}
		l.shut()
		if l.open(model.MusicSourceSpotify) == nil {
			out = now
		} else {
			out = output{} // tried again at the next check
		}
		l.startMu.Unlock()
	}
}

func (l *Listener) setLatency(out output) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.latency = out.latency
}

func openSpotify(onSamples func([]float32)) (int, func(), error) {
	return openApp(spotifyBundle, onSamples)
}

func openMic(onSamples func([]float32)) (int, func(), error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("audio indisponible : %w", err)
	}
	free := func() {
		_ = ctx.Uninit()
		ctx.Free()
	}
	cfg := malgo.DefaultDeviceConfig(malgo.Capture)
	cfg.Capture.Format = malgo.FormatF32
	cfg.Capture.Channels = 1
	cfg.SampleRate = micRate
	cfg.PeriodSizeInMilliseconds = 10
	samples := make([]float32, 0, 2048)
	device, err := malgo.InitDevice(ctx.Context, cfg, malgo.DeviceCallbacks{Data: func(_, in []byte, _ uint32) {
		samples = samples[:0]
		for i := 0; i+4 <= len(in); i += 4 {
			samples = append(samples, math.Float32frombits(binary.LittleEndian.Uint32(in[i:])))
		}
		onSamples(samples)
	}})
	if err != nil {
		free()
		return 0, nil, fmt.Errorf("micro introuvable : %w", err)
	}
	if err := device.Start(); err != nil {
		device.Uninit()
		free()
		return 0, nil, fmt.Errorf("micro refusé : %w", err)
	}
	return micRate, func() {
		_ = device.Stop()
		device.Uninit()
		free()
	}, nil
}

// Stop closes the input.
func (l *Listener) Stop() {
	l.startMu.Lock()
	defer l.startMu.Unlock()
	l.close()
}

// close also ends the watch of the output. startMu must be held.
func (l *Listener) close() {
	if l.quit != nil {
		close(l.quit)
		l.quit = nil
	}
	l.shut()
}

func (l *Listener) shut() {
	l.mu.Lock()
	stop := l.stop
	l.stop, l.analyzer = nil, nil
	l.mu.Unlock()
	// Outside the lock: stopping waits for the last samples, which take it.
	if stop != nil {
		stop()
		if l.sink != nil {
			l.sink.Reset()
		}
	}
}

// Music returns what is heard right now.
func (l *Listener) Music() model.Music {
	playing := l.playing()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.analyzer == nil {
		return model.Music{Error: l.err, Source: l.source}
	}
	// What was heard is shown when it comes out of the speakers.
	lead := l.lead()
	m := l.analyzer.State()
	due := time.Now().Add(time.Duration((lead + hearing) * float64(time.Second)))
	for i := len(l.heard) - 1; i >= 0; i-- {
		if m = l.heard[i].state; !l.heard[i].at.After(due) {
			break
		}
	}
	m.Source, m.Device = l.source, l.name
	// Where the music is right now, plus the lead: the analysis clock stops at the
	// last samples received.
	if pos := l.analyzer.beatPos(l.analyzer.now() + math.Min(time.Since(l.lastData).Seconds(), 0.2) + lead); pos >= 0 {
		m.BeatPos = pos
	}
	switch {
	case l.source == model.MusicSourceMic && time.Since(l.lastData) > 2*time.Second:
		// macOS feeds nothing when the permission was refused.
		m.Error = "le micro ne transmet rien : autorise-le dans Réglages Système > Confidentialité et sécurité > Micro"
	case l.source == model.MusicSourceSpotify && playing && time.Since(l.lastSound) > silenceAlert:
		m.Error = "Spotify joue mais je ne l'entends pas. Vérifie qu'il joue bien sur ce Mac, et que l'écoute est autorisée dans Réglages Système > Confidentialité et sécurité > Enregistrement de l'écran et de l'audio du système"
	}
	return m
}
