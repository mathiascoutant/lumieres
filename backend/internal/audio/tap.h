#include <CoreAudio/CoreAudio.h>
#include <stdint.h>

typedef struct app_tap app_tap;

// Listens to what one app plays, and to nothing else. Samples go to goTapSamples.
app_tap *app_tap_open(const char *bundle, uintptr_t handle, double *rate, OSStatus *status);
// Returns once no more samples can come.
void app_tap_close(app_tap *t);
// Identifies the current output of the Mac and its rate: a tap is reopened when it changes.
// latency is how long, in seconds, the sound handed to it takes to be heard.
void app_tap_output(AudioObjectID *device, double *rate, double *latency);
