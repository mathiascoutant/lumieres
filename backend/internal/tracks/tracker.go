package tracks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"lumieres/backend/internal/audio"
)

// build lays analysis frames out by position in the track. offset is what to add to
// the analysis clock to get the position; nothing is kept past end.
func build(id, title string, hops []audio.Hop, offset, end float64) *Map {
	m := &Map{ID: id, Title: title}
	var kept []audio.Hop
	for _, h := range hops {
		if p := h.At + offset; p >= 0 && p <= end {
			kept = append(kept, h)
		}
	}
	if len(kept) < 2 {
		return m
	}
	flux := make([]float64, len(kept))
	for i, h := range kept {
		flux[i] = h.Flux
	}
	sort.Float64s(flux)
	top := math.Max(1e-9, flux[len(flux)*995/1000])
	m.From = math.Ceil((kept[0].At+offset)*binRate) / binRate
	last := kept[len(kept)-1].At + offset
	bass, loud := kept[0].Bass, kept[0].Loud
	for i, k := 0, 0; m.at(i) <= last; i++ {
		for k+1 < len(kept) && math.Abs(kept[k+1].At+offset-m.at(i)) <= math.Abs(kept[k].At+offset-m.at(i)) {
			k++
		}
		if !kept[k].Ducked { // under a sound the level stays what it was
			bass, loud = kept[k].Bass, kept[k].Loud
		}
		m.Flux = append(m.Flux, byte(math.Round(255*math.Min(1, kept[k].Flux/top))))
		m.Bass = append(m.Bass, toByte(bass))
		m.Loud = append(m.Loud, toByte(loud))
	}
	return m
}

const (
	keepSeconds  = 20 * 60 // of analysis frames, at most
	jump         = 0.35    // seconds the player's clock may be off before it counts as a seek
	leastSeconds = 40      // a shorter play is not worth remembering

	alignWindow = 12  // seconds compared with the map
	alignLeast  = 5   // seconds needed to compare
	alignReach  = 40  // hundredths of a second searched each way
	alignScore  = 0.7 // correlation of the attacks above which it is the same moment
)

// Tracker follows the track playing: it lays what the analysis hears on the
// track's own clock, remembers it, and knows where the music is to the hundredth of
// a second once it has recognised a track heard before.
type Tracker struct {
	mu   sync.Mutex
	dir  string
	hops []audio.Hop

	id, title string
	duration  float64
	offsets   []float64 // position minus analysis clock, one per reading of the player
	from      float64   // analysis clock the current stretch of play starts at
	odd       []float64 // last readings that do not fit: a seek once there are two
	oddAt     float64

	known     *Map
	structure Structure
	aligned   bool
	offset    float64 // measured against known
	saving    sync.WaitGroup
}

func New(dir string) *Tracker { return &Tracker{dir: dir} }

// Hop takes one analysis frame.
func (t *Tracker) Hop(h audio.Hop) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hops = append(t.hops, h)
	if n := len(t.hops); n > 1000 && h.At-t.hops[0].At > keepSeconds {
		t.hops = append([]audio.Hop(nil), t.hops[n/4:]...)
	}
}

// Reset tells that the analysis clock starts again.
func (t *Tracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.close(math.Inf(1))
	t.id, t.hops, t.offsets, t.odd = "", nil, nil, nil
	t.known, t.structure, t.aligned = nil, Structure{}, false
}

// Wait returns once everything heard is on the disk.
func (t *Tracker) Wait() { t.saving.Wait() }

// Reading takes what the player says: at this moment of the analysis clock, the
// track is at position pos.
func (t *Tracker) Reading(id, title string, duration, pos, clock float64, playing bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if id == "" || !playing {
		if t.id != "" {
			t.close(clock - 1)
			t.id = ""
		}
		return
	}
	off := pos - clock
	switch {
	case id != t.id:
		start, end := clock, clock-pos // the new track started there
		if pos < 3 {                   // caught at its start: nothing of it is lost
			start = clock - pos
		}
		t.close(end)
		t.begin(id, title, duration, start, off)
		return
	case math.Abs(off-t.median()) > jump:
		if len(t.odd) > 0 && math.Abs(off-t.odd[0]) < jump { // the listener moved in the track
			t.close(t.oddAt - 1.5)
			t.begin(id, title, duration, t.oddAt, t.odd[0])
			t.offsets = append(t.offsets, off)
			return
		}
		t.odd, t.oddAt = []float64{off}, clock
		return
	}
	t.odd = nil
	t.offsets = append(t.offsets, off)
	t.align(clock)
}

func (t *Tracker) begin(id, title string, duration, from, offset float64) {
	if id != t.id {
		t.known, t.structure = t.load(id), Structure{}
		if t.known != nil {
			t.structure = Analyse(t.known)
		}
	}
	t.id, t.title, t.duration, t.from = id, title, duration, from
	t.offsets, t.odd, t.aligned = []float64{offset}, nil, false
}

func (t *Tracker) median() float64 {
	s := append([]float64(nil), t.offsets...)
	sort.Float64s(s)
	return s[len(s)/2]
}

// Position tells where the track is at a moment of the analysis clock. The structure
// comes with it once the track was recognised; exact tells so.
func (t *Tracker) Position(clock float64) (pos float64, st Structure, exact, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.id == "" || len(t.offsets) == 0 {
		return 0, Structure{}, false, false
	}
	if t.aligned {
		pos = clock + t.offset
		if pos < t.known.From || pos > t.known.From+t.known.seconds() {
			return pos, Structure{}, false, true // a part never heard: the live analysis tells
		}
		return pos, t.structure, true, true
	}
	return clock + t.median(), Structure{}, false, true
}

// align compares the attacks of the last seconds with those remembered.
func (t *Tracker) align(clock float64) {
	if t.known == nil {
		return
	}
	near := t.median()
	from := math.Max(t.from, clock-alignWindow)
	i := sort.Search(len(t.hops), func(i int) bool { return t.hops[i].At >= from })
	recent := t.hops[i:]
	if len(recent) == 0 || recent[len(recent)-1].At-from < alignLeast {
		return
	}
	lag, score := match(t.known, recent, near)
	if score < alignScore {
		return // another version, or a sound over the music: go on with what was found
	}
	t.offset, t.aligned = near+lag, true
}

// match finds how much to add to offset for the frames to fall on the map, seconds,
// and how alike they then are (1 when identical).
func match(m *Map, hops []audio.Hop, offset float64) (lag, score float64) {
	value := func(p float64) float64 { // between two values of the map
		x := (p - m.From) * binRate
		k := int(math.Floor(x))
		if k < 0 || k+1 >= len(m.Flux) {
			return -1
		}
		f := x - float64(k)
		return float64(m.Flux[k])*(1-f) + float64(m.Flux[k+1])*f
	}
	scores := make([]float64, 2*alignReach+1)
	best := -1
	for j := range scores {
		d := float64(j-alignReach) / binRate
		var n, sx, sy, sxx, syy, sxy float64
		for _, h := range hops {
			y := value(h.At + offset + d)
			if y < 0 {
				continue
			}
			x := h.Flux
			n, sx, sy, sxx, syy, sxy = n+1, sx+x, sy+y, sxx+x*x, syy+y*y, sxy+x*y
		}
		if n < float64(len(hops))/2 {
			continue
		}
		if v := (n*sxx - sx*sx) * (n*syy - sy*sy); v > 0 {
			scores[j] = (n*sxy - sx*sy) / math.Sqrt(v)
		}
		if best < 0 || scores[j] > scores[best] {
			best = j
		}
	}
	if best < 0 {
		return 0, 0
	}
	at := float64(best)
	if best > 0 && best < len(scores)-1 {
		y0, y1, y2 := scores[best-1], scores[best], scores[best+1]
		if d := y0 - 2*y1 + y2; d < 0 {
			at += 0.5 * (y0 - y2) / d
		}
	}
	return (at - alignReach) / binRate, scores[best]
}

// close remembers the stretch of play that ends at a moment of the analysis clock,
// when it tells more than what is already known of the track.
func (t *Tracker) close(end float64) {
	if t.id == "" || len(t.offsets) < 5 {
		return
	}
	offset := t.median()
	if t.aligned {
		offset = t.offset
	}
	if t.duration > 0 {
		end = math.Min(end, t.duration-offset)
	}
	i := sort.Search(len(t.hops), func(i int) bool { return t.hops[i].At >= t.from })
	j := sort.Search(len(t.hops), func(i int) bool { return t.hops[i].At > end })
	if j <= i {
		return
	}
	m := build(t.id, t.title, t.hops[i:j], offset, math.Inf(1))
	if m.seconds() < leastSeconds || t.known != nil && m.seconds() < t.known.seconds()+5 {
		return
	}
	t.known, t.structure = m, Analyse(m)
	t.saving.Add(1)
	go func() {
		defer t.saving.Done()
		if err := t.save(m); err != nil {
			log.Printf("mémoire des morceaux : %v", err)
			return
		}
		log.Printf("morceau retenu : %s (%.0f s)", m.Title, m.seconds())
	}()
}

func (t *Tracker) file(id string) string {
	sum := sha256.Sum256([]byte(id)) // an id is not always fit for a file name
	return filepath.Join(t.dir, hex.EncodeToString(sum[:12])+".json")
}

func (t *Tracker) load(id string) *Map {
	b, err := os.ReadFile(t.file(id))
	if err != nil {
		return nil
	}
	m := &Map{}
	if json.Unmarshal(b, m) != nil || m.ID != id || len(m.Bass) != len(m.Flux) || len(m.Loud) != len(m.Flux) {
		return nil
	}
	return m
}

func (t *Tracker) save(m *Map) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(t.dir, "*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp.Name(), t.file(m.ID))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
