package audio

// The decoding side of Opus, done by the Opus library itself. The library is
// built from source into _libs next to the program (scripts/build_win.ps1);

/*
#cgo CFLAGS: -I${SRCDIR}/../_libs/opus-1.4/include
#cgo LDFLAGS: ${SRCDIR}/../_libs/build-opus/libopus.a -lm
#include <stdlib.h>
#include "opus_c.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// opusDecoder holds one open decoder. Every field is hidden, because the
// number inside belongs to the C library.
type opusDecoder struct {
	handle unsafe.Pointer
}

func openOpus(channels int) (*opusDecoder, error) {
	var cerr C.int
	handle := C.indies_opus_open(C.int(channels), &cerr)
	if handle == nil {
		return nil, fmt.Errorf("the Opus decoder could not start (%s)", C.GoString(C.indies_opus_error(cerr)))
	}
	return &opusDecoder{handle: handle}, nil
}

func (d *opusDecoder) close() {
	if d.handle != nil {
		C.indies_opus_close(d.handle)
		d.handle = nil
	}
}

// decodeOne reads a single Opus packet. pcm must hold maxFrames*channels
// samples; the result is how many frames per channel were written.
func (d *opusDecoder) decodeOne(packet []byte, pcm []float32, maxFrames int) (int, error) {
	if d.handle == nil {
		return 0, errors.New("the Opus decoder is closed")
	}
	if len(packet) == 0 || len(pcm) == 0 {
		return 0, nil
	}
	n := C.indies_opus_decode(
		d.handle,
		(*C.uchar)(unsafe.Pointer(&packet[0])),
		C.int(len(packet)),
		(*C.float)(unsafe.Pointer(&pcm[0])),
		C.int(maxFrames),
	)
	if n < 0 {
		return 0, errors.New(C.GoString(C.indies_opus_error(n)))
	}
	return int(n), nil
}
