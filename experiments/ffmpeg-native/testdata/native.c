//go:build cgo && ffmpeg

#include <libavformat/avformat.h>
#include <libavutil/avutil.h>
#include <stdint.h>
#include <string.h>
#include "_cgo_export.h"

static int read_packet(void *opaque, uint8_t *buf, int size) {
    return goMediaRead((uintptr_t)opaque, buf, size);
}

static int write_packet(void *opaque, uint8_t *buf, int size) {
    return goMediaWrite((uintptr_t)opaque, buf, size);
}

static int64_t seek_packet(void *opaque, int64_t pos, int whence) {
    return goMediaSeek((uintptr_t)opaque, pos, whence);
}

static AVIOContext *open_io(uintptr_t key, int writing, int seekable) {
    const int capacity = 65536;
    uint8_t *buf = av_malloc(capacity);
    if (!buf) return NULL;
    AVIOContext *io = avio_alloc_context(buf, capacity, writing, (void *)key,
        writing ? NULL : read_packet, writing ? write_packet : NULL,
        seekable ? seek_packet : NULL);
    if (!io) av_free(buf);
    return io;
}

typedef struct {
    AVFormatContext *ctx;
    AVIOContext *io;
    AVPacket *packet;
    int index;
    AVRational clock;
} Track;

static int open_track(Track *track, uintptr_t key, int seekable, enum AVMediaType type,
                      AVFormatContext *out) {
    track->ctx = avformat_alloc_context();
    track->io = open_io(key, 0, seekable);
    track->packet = av_packet_alloc();
    if (!track->ctx || !track->io || !track->packet) return AVERROR(ENOMEM);
    track->ctx->pb = track->io;
    track->ctx->flags |= AVFMT_FLAG_CUSTOM_IO;
    int err = avformat_open_input(&track->ctx, NULL, NULL, NULL);
    if (err < 0) return err;
    err = avformat_find_stream_info(track->ctx, NULL);
    if (err < 0) return err;
    for (unsigned i = 0; i < track->ctx->nb_streams; i++) {
        AVStream *src = track->ctx->streams[i];
        if (src->codecpar->codec_type != type) continue;
        AVStream *dst = avformat_new_stream(out, NULL);
        if (!dst) return AVERROR(ENOMEM);
        err = avcodec_parameters_copy(dst->codecpar, src->codecpar);
        if (err < 0) return err;
        dst->codecpar->codec_tag = 0;
        track->index = i;
        track->clock = dst->time_base = src->time_base;
        return 0;
    }
    return AVERROR_STREAM_NOT_FOUND;
}

static int advance(Track *track) {
    for (;;) {
        int err = av_read_frame(track->ctx, track->packet);
        if (err < 0) return err;
        if (track->packet->stream_index == track->index) return 0;
        av_packet_unref(track->packet);
    }
}

static void close_io(AVIOContext **io) {
    if (*io) av_freep(&(*io)->buffer);
    avio_context_free(io);
}

// Only the two host-provided streams are available. Keep one packet pending
// per track and interleave by decode timestamp before writing to the Go sink.
int remux(uintptr_t video, uintptr_t audio, uintptr_t output, int vs, int as, const char *format, const char *title) {
    Track tracks[2] = {0};
    AVFormatContext *out = NULL;
    AVIOContext *sink = NULL;
    AVDictionary *options = NULL;
    int err = avformat_alloc_output_context2(&out, NULL, format, NULL);
    if (err < 0) goto done;
    sink = open_io(output, 1, 0);
    if (!sink) { err = AVERROR(ENOMEM); goto done; }
    out->pb = sink;
    out->flags |= AVFMT_FLAG_CUSTOM_IO;
    err = open_track(&tracks[0], video, vs, AVMEDIA_TYPE_VIDEO, out);
    if (err < 0) goto done;
    err = open_track(&tracks[1], audio, as, AVMEDIA_TYPE_AUDIO, out);
    if (err < 0) goto done;
    if (title) {
        err = av_dict_set(&out->metadata, "title", title, 0);
        if (err < 0) goto done;
    }
    if (strcmp(format, "mp4") == 0) {
        err = av_dict_set(&options, "movflags", "frag_keyframe+empty_moov+default_base_moof", 0);
    } else if (strcmp(format, "webm") == 0 || strcmp(format, "matroska") == 0) {
        out->flags |= AVFMT_FLAG_BITEXACT;
        err = av_dict_set(&options, "live", "1", 0);
    }
    if (err < 0) goto done;
    err = avformat_write_header(out, &options);
    if (err < 0) goto done;
    int status[2] = {advance(&tracks[0]), advance(&tracks[1])};
    for (;;) {
        for (int i = 0; i < 2; ++i) {
            if (status[i] < 0 && status[i] != AVERROR_EOF) { err = status[i]; goto done; }
        }
        if (status[0] == AVERROR_EOF && status[1] == AVERROR_EOF) break;
        int i = status[0] == AVERROR_EOF || (status[1] == 0 &&
            av_compare_ts(tracks[0].packet->dts, tracks[0].clock,
                          tracks[1].packet->dts, tracks[1].clock) > 0);
        Track *track = &tracks[i];
        av_packet_rescale_ts(track->packet, track->clock, out->streams[i]->time_base);
        track->packet->stream_index = i;
        track->packet->pos = -1;
        err = av_interleaved_write_frame(out, track->packet);
        if (err < 0) goto done;
        status[i] = advance(track);
    }
    err = av_write_trailer(out);
    avio_flush(sink);
    if (err >= 0 && sink->error < 0) err = sink->error;
done:
    av_dict_free(&options);
    for (int i = 0; i < 2; ++i) {
        av_packet_free(&tracks[i].packet);
        avformat_close_input(&tracks[i].ctx);
        close_io(&tracks[i].io);
    }
    avformat_free_context(out);
    close_io(&sink);
    return err;
}
