#include <stdlib.h>
#include <opus.h>
#include "opus_c.h"

void *indies_opus_open(int channels, int *err) {
    int status = 0;
    OpusDecoder *dec = opus_decoder_create(48000, channels, &status);
    if (err) {
        *err = status;
    }
    if (status != OPUS_OK || dec == NULL) {
        if (dec) {
            opus_decoder_destroy(dec);
        }
        return NULL;
    }
    return (void *)dec;
}

int indies_opus_decode(void *dec, const unsigned char *packet, int len,
                       float *pcm, int max_frames) {
    if (dec == NULL || pcm == NULL) {
        return OPUS_BAD_ARG;
    }
    return opus_decode_float((OpusDecoder *)dec, packet, len, pcm, max_frames, 0);
}

void indies_opus_close(void *dec) {
    if (dec != NULL) {
        opus_decoder_destroy((OpusDecoder *)dec);
    }
}

const char *indies_opus_error(int code) {
    return opus_strerror(code);
}
