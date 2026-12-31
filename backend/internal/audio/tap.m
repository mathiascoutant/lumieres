#import <CoreAudio/AudioHardwareTapping.h>
#import <CoreAudio/CATapDescription.h>
#import <Foundation/Foundation.h>

#include "_cgo_export.h"
#include "tap.h"

struct app_tap {
	AudioObjectID tap, device;
	AudioDeviceIOProcID proc;
	dispatch_queue_t queue;
};

static OSStatus read_property(AudioObjectID object, AudioObjectPropertySelector selector, void *out, UInt32 size) {
	AudioObjectPropertyAddress address = {selector, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
	return AudioObjectGetPropertyData(object, &address, 0, NULL, &size, out);
}

static UInt32 output_frames(AudioObjectID object, AudioObjectPropertySelector selector) {
	AudioObjectPropertyAddress address = {selector, kAudioObjectPropertyScopeOutput, kAudioObjectPropertyElementMain};
	UInt32 value = 0, size = sizeof value;
	return AudioObjectGetPropertyData(object, &address, 0, NULL, &size, &value) == noErr ? value : 0;
}

void app_tap_output(AudioObjectID *device, double *rate, double *latency) {
	*device = kAudioObjectUnknown;
	*rate = *latency = 0;
	if (read_property(kAudioObjectSystemObject, kAudioHardwarePropertyDefaultOutputDevice, device, sizeof *device) != noErr) return;
	if (read_property(*device, kAudioDevicePropertyNominalSampleRate, rate, sizeof *rate) != noErr || *rate <= 0) return;
	UInt32 frames = output_frames(*device, kAudioDevicePropertyLatency) + output_frames(*device, kAudioDevicePropertySafetyOffset);
	AudioObjectID streams[8];
	UInt32 size = sizeof streams, streamLatency = 0;
	AudioObjectPropertyAddress address = {kAudioDevicePropertyStreams, kAudioObjectPropertyScopeOutput, kAudioObjectPropertyElementMain};
	if (AudioObjectGetPropertyData(*device, &address, 0, NULL, &size, streams) == noErr && size >= sizeof streams[0] &&
		read_property(streams[0], kAudioStreamPropertyLatency, &streamLatency, sizeof streamLatency) == noErr)
		frames += streamLatency;
	*latency = frames / *rate;
}

void app_tap_close(app_tap *t) {
	if (t->proc) {
		AudioDeviceStop(t->device, t->proc);
		AudioDeviceDestroyIOProcID(t->device, t->proc);
	}
	if (t->queue) dispatch_sync(t->queue, ^{});
	if (t->device) AudioHardwareDestroyAggregateDevice(t->device);
	if (t->tap) {
		if (@available(macOS 14.2, *)) AudioHardwareDestroyProcessTap(t->tap);
	}
	t->queue = nil;
	free(t);
}

API_AVAILABLE(macos(26.0))
static OSStatus start_tap(app_tap *t, NSString *bundle, uintptr_t handle, double *rate) {
	CATapDescription *desc = [[CATapDescription alloc] initMonoMixdownOfProcesses:@[]];
	desc.name = @"Lumieres";
	desc.bundleIDs = @[ bundle ];
	// The app may be opened, or restarted, after the server.
	desc.processRestoreEnabled = YES;
	desc.privateTap = YES;
	desc.muteBehavior = CATapUnmuted;
	OSStatus status = AudioHardwareCreateProcessTap(desc, &t->tap);
	if (status != noErr) return status;

	NSDictionary *spec = @{
		@kAudioAggregateDeviceNameKey : @"Lumieres",
		@kAudioAggregateDeviceUIDKey : NSUUID.UUID.UUIDString,
		@kAudioAggregateDeviceIsPrivateKey : @YES,
		@kAudioAggregateDeviceTapListKey : @[ @{@kAudioSubTapUIDKey : desc.UUID.UUIDString} ],
	};
	status = AudioHardwareCreateAggregateDevice((__bridge CFDictionaryRef)spec, &t->device);
	if (status != noErr) return status;
	status = read_property(t->device, kAudioDevicePropertyNominalSampleRate, rate, sizeof *rate);
	if (status != noErr) return status;

	t->queue = dispatch_queue_create("lumieres.tap", DISPATCH_QUEUE_SERIAL);
	status = AudioDeviceCreateIOProcIDWithBlock(&t->proc, t->device, t->queue,
		^(const AudioTimeStamp *now, const AudioBufferList *in, const AudioTimeStamp *inTime, AudioBufferList *out, const AudioTimeStamp *outTime) {
			if (in->mNumberBuffers == 0 || in->mBuffers[0].mData == NULL) return;
			const AudioBuffer *b = &in->mBuffers[0];
			goTapSamples(handle, (float *)b->mData, (int)(b->mDataByteSize / sizeof(float)), (int)b->mNumberChannels);
		});
	if (status != noErr) return status;
	return AudioDeviceStart(t->device, t->proc);
}

app_tap *app_tap_open(const char *bundle, uintptr_t handle, double *rate, OSStatus *status) {
	*status = kAudioHardwareUnsupportedOperationError;
	if (@available(macOS 26.0, *)) {
		app_tap *t = calloc(1, sizeof *t);
		*status = start_tap(t, @(bundle), handle, rate);
		if (*status == noErr) return t;
		app_tap_close(t);
	}
	return NULL;
}
