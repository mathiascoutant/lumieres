package audio

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework CoreAudio -framework Foundation
#include <stdlib.h>
#include "tap.h"
*/
import "C"

import (
	"fmt"
	"runtime/cgo"
	"unsafe"
)

const spotifyBundle = "com.spotify.client"

// output is where the Mac plays: its rate drives the rate of a tap.
type output struct {
	device  uint32
	rate    float64
	latency float64 // seconds before the sound is heard, as the Mac knows it
}

func currentOutput() output {
	var device C.AudioObjectID
	var rate, latency C.double
	C.app_tap_output(&device, &rate, &latency)
	return output{uint32(device), float64(rate), float64(latency)}
}

// openApp hands over what one app plays, whatever output and volume the Mac uses.
// macOS asks for a permission the first time, and hands silence over without it.
func openApp(bundle string, onSamples func([]float32)) (rate int, stop func(), err error) {
	name := C.CString(bundle)
	defer C.free(unsafe.Pointer(name))
	handle := cgo.NewHandle(onSamples)
	var status C.OSStatus
	var r C.double
	tap := C.app_tap_open(name, C.uintptr_t(handle), &r, &status)
	if tap == nil {
		handle.Delete()
		return 0, nil, fmt.Errorf("impossible d'écouter Spotify, il faut macOS 26 ou plus récent (code %d)", int(status))
	}
	return int(r), func() {
		C.app_tap_close(tap)
		handle.Delete()
	}, nil
}

//export goTapSamples
func goTapSamples(handle C.uintptr_t, data *C.float, count, channels C.int) {
	in := unsafe.Slice((*float32)(unsafe.Pointer(data)), int(count))
	if channels > 1 {
		mono := make([]float32, 0, int(count/channels))
		for i := 0; i+int(channels) <= len(in); i += int(channels) {
			var sum float32
			for _, v := range in[i : i+int(channels)] {
				sum += v
			}
			mono = append(mono, sum/float32(channels))
		}
		in = mono
	}
	cgo.Handle(handle).Value().(func([]float32))(in)
}
