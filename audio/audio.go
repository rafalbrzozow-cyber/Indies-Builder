package audio

/*
#cgo CFLAGS: -I${SRCDIR}/../_libs/libogg-1.3.5/include -I${SRCDIR}/../_libs/libvorbis-1.3.7/include
#cgo LDFLAGS: ${SRCDIR}/../_libs/build-vorbis/lib/libvorbisenc.a ${SRCDIR}/../_libs/build-vorbis/lib/libvorbisfile.a ${SRCDIR}/../_libs/build-vorbis/lib/libvorbis.a ${SRCDIR}/../_libs/build-ogg/libogg.a -lm
#include <stdlib.h>
int ind_decode_ogg(const char *path, float **out_samples, long *out_frames, int *out_channels, int *out_rate, int *out_gaps);
int ind_encode_ogg(const char *path, const float *samples, long frames, int channels, int rate, float quality);
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// Track to odczytany dzwiek: probki przeplecione kanalami, wartosci -1..1.
type Track struct {
	Samples  []float32
	Channels int
	Rate     int
	Frames   int
	Gaps     int // ile razy dzwiek mial uszkodzony fragment
}

func DecodeOgg(path string) (*Track, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))

	var buf *C.float
	var frames C.long
	var channels, rate, gaps C.int
	rc := C.ind_decode_ogg(cpath, &buf, &frames, &channels, &rate, &gaps)
	if rc != 0 {
		return nil, fmt.Errorf("nie mozna odczytac dzwieku (kod %d)", int(rc))
	}
	defer C.free(unsafe.Pointer(buf))

	n := int(frames) * int(channels)
	out := make([]float32, n)
	if n > 0 {
		src := unsafe.Slice((*float32)(unsafe.Pointer(buf)), n)
		copy(out, src)
	}
	return &Track{Samples: out, Channels: int(channels), Rate: int(rate), Frames: int(frames), Gaps: int(gaps)}, nil
}

func (t *Track) EncodeOgg(path string, quality float32) error {
	if t.Channels < 1 || t.Frames < 1 {
		return errors.New("brak probek do zapisania")
	}
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))

	rc := C.ind_encode_ogg(cpath, (*C.float)(unsafe.Pointer(&t.Samples[0])),
		C.long(t.Frames), C.int(t.Channels), C.int(t.Rate), C.float(quality))
	if rc != 0 {
		return fmt.Errorf("nie mozna zapisac dzwieku (kod %d)", int(rc))
	}
	return nil
}

// MixStereo sumuje wybrane pary kanalow w jeden stereo utwor i pilnuje, zeby nic nie przesterowalo.
func (t *Track) MixStereo(pairs [][2]int, gain float32) *Track {
	if len(pairs) == 0 || t.Channels < 2 {
		return t
	}
	out := make([]float32, t.Frames*2)
	for i := 0; i < t.Frames; i++ {
		var l, r float32
		for _, p := range pairs {
			if p[0] < t.Channels && p[1] < t.Channels {
				l += t.Samples[i*t.Channels+p[0]]
				r += t.Samples[i*t.Channels+p[1]]
			}
		}
		out[i*2] = l * gain
		out[i*2+1] = r * gain
	}
	mixed := &Track{Samples: out, Channels: 2, Rate: t.Rate, Frames: t.Frames}
	mixed.limit(0.98)
	return mixed
}

// limit lagodnie sciska glosniejsze fragmenty, zeby nie trzeszczalo.
func (t *Track) limit(ceiling float32) {
	var peak float32
	for _, v := range t.Samples {
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	if peak <= ceiling || peak == 0 {
		return
	}
	k := ceiling / peak
	for i := range t.Samples {
		t.Samples[i] *= k
	}
}
