package soundboard

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

const (
	analysisRate   = 8000              // Hz, plenty to tell a sound from silence
	analysisWindow = analysisRate / 20 // 50 ms
	quietRatio     = 0.0316            // 30 dB under the loudest moment: covered by the music coming back
	analysisLimit  = 30 * time.Second
)

var durationLine = regexp.MustCompile(`estimated duration: ([0-9.]+) sec`)

// Length reads how long an audio file is heard, in ms, leaving out the silence at its
// end. It fails on anything macOS cannot play.
func Length(path string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), analysisLimit)
	defer cancel()
	out, err := exec.CommandContext(ctx, "afinfo", path).Output()
	m := durationLine.FindSubmatch(out)
	if err != nil || m == nil {
		return 0, errors.New("ce fichier audio est illisible : essaie un MP3, un M4A ou un WAV")
	}
	sec, _ := strconv.ParseFloat(string(m[1]), 64)
	if sec <= 0 {
		return 0, errors.New("ce fichier audio est vide")
	}
	full := int(sec * 1000)
	pcm, err := decode(ctx, path)
	if err != nil {
		log.Printf("son : silence de fin non mesuré : %v", err)
		return full, nil
	}
	if heard := heardMs(pcm); heard > 0 {
		return min(heard, full), nil
	}
	return full, nil
}

// decode returns the file as mono samples at analysisRate.
func decode(ctx context.Context, path string) ([]int16, error) {
	dir, err := os.MkdirTemp("", "lumieres-son")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	wav := filepath.Join(dir, "son.wav")
	format := "LEI16@" + strconv.Itoa(analysisRate)
	if err := exec.CommandContext(ctx, "afconvert", "-f", "WAVE", "-d", format, "-c", "1", path, wav).Run(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(wav)
	if err != nil {
		return nil, err
	}
	if len(raw) < 12 {
		return nil, errors.New("WAV tronqué")
	}
	for rest := raw[12:]; len(rest) >= 8; { // chunks: name, size, content
		size := int(binary.LittleEndian.Uint32(rest[4:]))
		body := rest[8:]
		if size > len(body) {
			size = len(body)
		}
		if bytes.Equal(rest[:4], []byte("data")) {
			pcm := make([]int16, size/2)
			for i := range pcm {
				pcm[i] = int16(binary.LittleEndian.Uint16(body[2*i:]))
			}
			return pcm, nil
		}
		rest = body[min(size+size%2, len(body)):]
	}
	return nil, errors.New("WAV sans données")
}

// heardMs is when the last moment loud enough ends, 0 for a silent file.
func heardMs(pcm []int16) int {
	var levels []float64
	peak := 0.0
	for i := 0; i < len(pcm); i += analysisWindow {
		window := pcm[i:min(i+analysisWindow, len(pcm))]
		sum := 0.0
		for _, v := range window {
			sum += float64(v) * float64(v)
		}
		level := math.Sqrt(sum / float64(len(window)))
		levels = append(levels, level)
		peak = max(peak, level)
	}
	for i := len(levels) - 1; i >= 0 && peak > 0; i-- {
		if levels[i] >= peak*quietRatio {
			return min((i+1)*analysisWindow, len(pcm)) * 1000 / analysisRate
		}
	}
	return 0
}
