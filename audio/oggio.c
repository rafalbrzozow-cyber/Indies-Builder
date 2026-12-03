// Audio layer on top of libogg + libvorbis, linked statically.
// That way the program needs no external tools.

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <vorbis/vorbisfile.h>
#include <vorbis/vorbisenc.h>

// Read the whole Ogg Vorbis file into memory as float samples (interleaved).
int ind_decode_ogg(const char *path, float **out_samples, long *out_frames,
                   int *out_channels, int *out_rate, int *out_gaps) {
    OggVorbis_File vf;
    if (ov_fopen(path, &vf) != 0) return 1;

    vorbis_info *vi = ov_info(&vf, -1);
    if (!vi) { ov_clear(&vf); return 2; }

    int channels = vi->channels;
    int rate = vi->rate;
    long capacity = (long)rate * channels * 600; // up to 10 minutes
    float *buf = (float *)malloc(sizeof(float) * (size_t)capacity);
    if (!buf) { ov_clear(&vf); return 3; }

    long total = 0; // in samples per channel
    int bs = 0;
    int gaps = 0;
    for (;;) {
        float **pcm = NULL;
        long got = ov_read_float(&vf, &pcm, 4096, NULL);
        if (got == 0) break;
        if (got < 0) {
            // damaged fragment or gap - skip it and keep going
            gaps++;
            if (gaps > 200) break;
            continue;
        }
        bs = (int)got;
        if ((total + bs) * channels > capacity) {
            capacity *= 2;
            float *nb = (float *)realloc(buf, sizeof(float) * (size_t)capacity);
            if (!nb) { free(buf); ov_clear(&vf); return 3; }
            buf = nb;
        }
        for (int i = 0; i < bs; i++) {
            for (int c = 0; c < channels; c++) {
                buf[(total + i) * channels + c] = pcm[c][i];
            }
        }
        total += bs;
    }
    ov_clear(&vf);

    *out_samples = buf;
    *out_frames = total;
    *out_channels = channels;
    *out_rate = rate;
    if (out_gaps) *out_gaps = gaps;
    return 0;
}

// Write float samples to an Ogg Vorbis file (quality 0..1).
int ind_encode_ogg(const char *path, const float *samples, long frames,
                   int channels, int rate, float quality) {
    vorbis_info vi;
    vorbis_comment vc;
    vorbis_dsp_state vd;
    vorbis_block vb;
    ogg_stream_state os;
    ogg_page og;
    ogg_packet op;

    vorbis_info_init(&vi);
    if (vorbis_encode_init_vbr(&vi, channels, rate, quality) != 0) {
        vorbis_info_clear(&vi);
        return 1;
    }

    vorbis_comment_init(&vc);
    vorbis_comment_add_tag(&vc, "ENCODER", "IndiesBuilder");

    vorbis_analysis_init(&vd, &vi);
    vorbis_block_init(&vd, &vb);
    ogg_stream_init(&os, 20251202);

    ogg_packet h1, h2, h3;
    vorbis_analysis_headerout(&vd, &vc, &h1, &h2, &h3);
    ogg_stream_packetin(&os, &h1);
    ogg_stream_packetin(&os, &h2);
    ogg_stream_packetin(&os, &h3);

    FILE *f = fopen(path, "wb");
    if (!f) {
        ogg_stream_clear(&os); vorbis_block_clear(&vb);
        vorbis_dsp_clear(&vd); vorbis_comment_clear(&vc);
        vorbis_info_clear(&vi);
        return 2;
    }

    // Headers must land on their own pages.
    while (ogg_stream_flush(&os, &og)) {
        fwrite(og.header, 1, (size_t)og.header_len, f);
        fwrite(og.body, 1, (size_t)og.body_len, f);
    }

    long pos = 0;
    int ok = 1;
    while (pos < frames) {
        long chunk = frames - pos;
        if (chunk > 1024) chunk = 1024;

        float **buffer = vorbis_analysis_buffer(&vd, (int)chunk);
        if (!buffer) { ok = 0; break; }
        for (long i = 0; i < chunk; i++) {
            for (int c = 0; c < channels; c++) {
                buffer[c][i] = samples[(pos + i) * channels + c];
            }
        }
        vorbis_analysis_wrote(&vd, (int)chunk);
        pos += chunk;

        while (vorbis_analysis_blockout(&vd, &vb) == 1) {
            vorbis_analysis(&vb, NULL);
            vorbis_bitrate_addblock(&vb);
            while (vorbis_bitrate_flushpacket(&vd, &op)) {
                ogg_stream_packetin(&os, &op);
                while (ogg_stream_pageout(&os, &og)) {
                    fwrite(og.header, 1, (size_t)og.header_len, f);
                    fwrite(og.body, 1, (size_t)og.body_len, f);
                }
            }
        }
    }

    if (ok) {
        vorbis_analysis_wrote(&vd, 0);
        while (vorbis_analysis_blockout(&vd, &vb) == 1) {
            vorbis_analysis(&vb, NULL);
            vorbis_bitrate_addblock(&vb);
            while (vorbis_bitrate_flushpacket(&vd, &op)) {
                ogg_stream_packetin(&os, &op);
                while (ogg_stream_pageout(&os, &og)) {
                    fwrite(og.header, 1, (size_t)og.header_len, f);
                    fwrite(og.body, 1, (size_t)og.body_len, f);
                }
            }
        }
        while (ogg_stream_flush(&os, &og)) {
            fwrite(og.header, 1, (size_t)og.header_len, f);
            fwrite(og.body, 1, (size_t)og.body_len, f);
        }
    }

    fclose(f);
    ogg_stream_clear(&os);
    vorbis_block_clear(&vb);
    vorbis_dsp_clear(&vd);
    vorbis_comment_clear(&vc);
    vorbis_info_clear(&vi);
    return ok ? 0 : 3;
}
