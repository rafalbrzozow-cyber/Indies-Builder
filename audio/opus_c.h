/* Small bridge to the Opus decoder library (libopus, built from source in
   _libs). Only the three calls the program needs are wrapped, so the rest of
   the program stays plain Go. */

#ifndef INDIES_OPUS_C_H
#define INDIES_OPUS_C_H

/* Opens a decoder for one Opus stream with the given channel count.
   Returns NULL on failure and writes the library's error code to err. */
void *indies_opus_open(int channels, int *err);

/* Decodes one Opus packet into interleaved float samples. Returns the number
   of frames per channel, or a negative error code. */
int indies_opus_decode(void *dec, const unsigned char *packet, int len,
                       float *pcm, int max_frames);

/* Frees a decoder. */
void indies_opus_close(void *dec);

/* Plain words for an error code the library returned. */
const char *indies_opus_error(int code);

#endif
