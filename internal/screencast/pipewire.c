#include "pipewire.h"

#include <errno.h>
#include <limits.h>
#include <stdarg.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

#include <pipewire/pipewire.h>
#include <spa/param/video/format-utils.h>
#include <spa/utils/result.h>

// This function is implemented by the Go file below. PipeWire's process
// callback copies the active buffer before invoking it; no C pointer is kept
// after the callback returns.
extern void lamhaPipewireFrame(uintptr_t handle, const uint8_t *data,
                               uint32_t size, uint32_t width, uint32_t height,
                               int32_t stride, uint32_t format);

struct lamha_pw_capture {
    struct pw_thread_loop *loop;
    struct pw_context *context;
    struct pw_core *core;
    struct pw_stream *stream;
    struct spa_hook stream_listener;

    uintptr_t handle;
    uint32_t width;
    uint32_t height;
    enum spa_video_format format;
    int32_t stride;
    int got_frame;
    int failed;
    char error[256];
};

static void set_error(struct lamha_pw_capture *capture, const char *format, ...)
{
    va_list args;

    if (capture->failed && capture->error[0] != '\0')
        return;
    capture->failed = 1;
    va_start(args, format);
    vsnprintf(capture->error, sizeof(capture->error), format, args);
    va_end(args);
}

static void signal_loop(struct lamha_pw_capture *capture)
{
    if (capture->loop != NULL)
        pw_thread_loop_signal(capture->loop, false);
}

static uint32_t format_code(enum spa_video_format format)
{
    // Keep the value passed over cgo independent of SPA enum numbering.
    switch (format) {
    case SPA_VIDEO_FORMAT_BGRx:
        return 1;
    case SPA_VIDEO_FORMAT_BGRA:
        return 2;
    case SPA_VIDEO_FORMAT_RGBA:
        return 3;
    case SPA_VIDEO_FORMAT_RGBx:
        return 4;
    case SPA_VIDEO_FORMAT_xRGB:
        return 5;
    case SPA_VIDEO_FORMAT_ARGB:
        return 6;
    case SPA_VIDEO_FORMAT_ABGR:
        return 7;
    case SPA_VIDEO_FORMAT_xBGR:
        return 8;
    default:
        return 0;
    }
}

static void on_state_changed(void *data, enum pw_stream_state old_state,
                             enum pw_stream_state state, const char *error)
{
    struct lamha_pw_capture *capture = data;

    (void)old_state;
    if (state == PW_STREAM_STATE_ERROR) {
        set_error(capture, "PipeWire stream error: %s",
                  error != NULL ? error : "unknown error");
        signal_loop(capture);
    }
}

static void on_param_changed(void *data, uint32_t id,
                             const struct spa_pod *param)
{
    struct lamha_pw_capture *capture = data;
    struct spa_video_info_raw raw = SPA_VIDEO_INFO_RAW_INIT();

    if (param == NULL || id != SPA_PARAM_Format)
        return;
    if (spa_format_video_raw_parse(param, &raw) < 0) {
        set_error(capture, "PipeWire returned an invalid raw video format");
        signal_loop(capture);
        return;
    }
    if (raw.size.width == 0 || raw.size.height == 0) {
        set_error(capture, "PipeWire returned an empty video size");
        signal_loop(capture);
        return;
    }

    capture->width = raw.size.width;
    capture->height = raw.size.height;
    capture->format = raw.format;
    capture->stride = (int32_t)(raw.size.width * 4);
    if (format_code(raw.format) == 0) {
        set_error(capture, "unsupported PipeWire pixel format %u",
                  (unsigned)raw.format);
        signal_loop(capture);
        return;
    }
    signal_loop(capture);
}

static void on_process(void *data)
{
    struct lamha_pw_capture *capture = data;
    struct pw_buffer *pipewire_buffer;
    struct spa_buffer *buffer;
    struct spa_data *plane;
    uint32_t size;
    uint32_t offset;
    uint32_t available;
    uint64_t expected;
    uint32_t code;

    pipewire_buffer = pw_stream_dequeue_buffer(capture->stream);
    if (pipewire_buffer == NULL)
        return;
    buffer = pipewire_buffer->buffer;
    if (buffer == NULL || buffer->n_datas == 0)
        goto done;

    plane = &buffer->datas[0];
    offset = plane->chunk != NULL ? plane->chunk->offset : 0;
    size = plane->chunk != NULL ? plane->chunk->size : 0;
    if (plane->data == NULL || offset > plane->maxsize) {
        set_error(capture, "PipeWire supplied an unmapped frame buffer");
        signal_loop(capture);
        goto done;
    }
    available = plane->maxsize - offset;
    if (size != 0 && size < available)
        available = size;
    if (capture->width == 0 || capture->height == 0) {
        set_error(capture, "PipeWire delivered a frame before format negotiation");
        signal_loop(capture);
        goto done;
    }

    capture->stride = plane->chunk != NULL && plane->chunk->stride != 0
        ? plane->chunk->stride
        : (int32_t)(capture->width * 4);
    if (capture->stride <= 0) {
        set_error(capture, "PipeWire returned an invalid frame stride");
        signal_loop(capture);
        goto done;
    }
    expected = (uint64_t)(capture->height - 1) *
               (uint32_t)capture->stride + (uint64_t)capture->width * 4;
    // GoBytes takes a signed int length; never truncate the native size.
    if ((uint64_t)capture->width * 4 > (uint32_t)capture->stride ||
        expected > INT_MAX || available < expected) {
        set_error(capture, "PipeWire frame has invalid size or stride");
        signal_loop(capture);
        goto done;
    }

    code = format_code(capture->format);
    if (code == 0) {
        set_error(capture, "unsupported PipeWire pixel format %u",
                  (unsigned)capture->format);
        signal_loop(capture);
        goto done;
    }

    // lamhaPipewireFrame copies the bytes into Go memory synchronously. The
    // SPA buffer is queued again only after that callback returns.
    lamhaPipewireFrame(capture->handle,
                       (const uint8_t *)plane->data + offset,
                       (uint32_t)expected, capture->width, capture->height,
                       capture->stride, code);
    capture->got_frame = 1;
    signal_loop(capture);

done:
    pw_stream_queue_buffer(capture->stream, pipewire_buffer);
}

static const struct pw_stream_events stream_events = {
    PW_VERSION_STREAM_EVENTS,
    .state_changed = on_state_changed,
    .param_changed = on_param_changed,
    .process = on_process,
};

static void destroy_capture(struct lamha_pw_capture *capture)
{
    if (capture == NULL)
        return;
    if (capture->stream != NULL) {
        pw_stream_destroy(capture->stream);
        capture->stream = NULL;
    }
    if (capture->core != NULL) {
        pw_core_disconnect(capture->core);
        capture->core = NULL;
    }
    if (capture->context != NULL) {
        pw_context_destroy(capture->context);
        capture->context = NULL;
    }
    if (capture->loop != NULL) {
        pw_thread_loop_destroy(capture->loop);
        capture->loop = NULL;
    }
}

int lamha_pw_capture_one(int fd, uint32_t node_id, uintptr_t handle,
                         int timeout_sec, char *error, size_t error_size)
{
    struct lamha_pw_capture capture = {0};
    uint8_t params_buffer[1024];
    struct spa_pod_builder pod_builder;
    const struct spa_pod *params[1];
    int result = -1;
    int wait_result;
    int remote_owned = 0;

    if (error != NULL && error_size > 0)
        error[0] = '\0';
    if (fd < 0 || node_id == 0) {
        if (error != NULL && error_size > 0)
            snprintf(error, error_size, "invalid PipeWire fd or node ID");
        return -EINVAL;
    }
    if (timeout_sec < 1)
        timeout_sec = 1;

    pw_init(NULL, NULL);
    capture.handle = handle;
    capture.loop = pw_thread_loop_new("lamha-window-capture", NULL);
    if (capture.loop == NULL) {
        snprintf(capture.error, sizeof(capture.error),
                 "could not create PipeWire thread loop");
        goto done;
    }
    capture.context = pw_context_new(pw_thread_loop_get_loop(capture.loop),
                                     NULL, 0);
    if (capture.context == NULL) {
        snprintf(capture.error, sizeof(capture.error),
                 "could not create PipeWire context");
        goto done;
    }
    capture.core = pw_context_connect_fd(capture.context, fd, NULL, 0);
    if (capture.core == NULL) {
        snprintf(capture.error, sizeof(capture.error),
                 "could not connect to portal PipeWire remote: %s",
                 strerror(errno));
        goto done;
    }
    remote_owned = 1;
    capture.stream = pw_stream_new(
        capture.core, "Lamha window capture",
        pw_properties_new(PW_KEY_MEDIA_TYPE, "Video",
                          PW_KEY_MEDIA_CATEGORY, "Capture",
                          PW_KEY_MEDIA_ROLE, "Screen",
                          NULL));
    if (capture.stream == NULL) {
        snprintf(capture.error, sizeof(capture.error),
                 "could not create PipeWire stream");
        goto done;
    }
    pw_stream_add_listener(capture.stream, &capture.stream_listener,
                           &stream_events, &capture);

    // Give the portal source an explicit raw-video format set. A NULL params
    // array leaves some PipeWire versions with no negotiated format at all;
    // these are the packed 4-byte layouts converted by the Go image path.
    pod_builder = SPA_POD_BUILDER_INIT(params_buffer, sizeof(params_buffer));
    params[0] = spa_pod_builder_add_object(
        &pod_builder, SPA_TYPE_OBJECT_Format, SPA_PARAM_EnumFormat,
        SPA_FORMAT_mediaType, SPA_POD_Id(SPA_MEDIA_TYPE_video),
        SPA_FORMAT_mediaSubtype, SPA_POD_Id(SPA_MEDIA_SUBTYPE_raw),
        SPA_FORMAT_VIDEO_format,
        SPA_POD_CHOICE_ENUM_Id(4,
                               SPA_VIDEO_FORMAT_BGRx,
                               SPA_VIDEO_FORMAT_BGRA,
                               SPA_VIDEO_FORMAT_RGBA,
                               SPA_VIDEO_FORMAT_RGBx),
        0);
    if (params[0] == NULL) {
        snprintf(capture.error, sizeof(capture.error),
                 "could not build PipeWire video format negotiation");
        goto done;
    }

    if (pw_thread_loop_start(capture.loop) < 0) {
        snprintf(capture.error, sizeof(capture.error),
                 "could not start PipeWire thread loop");
        goto done;
    }

    pw_thread_loop_lock(capture.loop);
    result = pw_stream_connect(capture.stream, PW_DIRECTION_INPUT, node_id,
                               PW_STREAM_FLAG_AUTOCONNECT |
                               PW_STREAM_FLAG_MAP_BUFFERS |
                               PW_STREAM_FLAG_RT_PROCESS,
                               params, 1);
    if (result < 0) {
        set_error(&capture, "could not connect PipeWire stream: %s",
                  spa_strerror(result));
    } else {
        while (!capture.got_frame && !capture.failed) {
            wait_result = pw_thread_loop_timed_wait(capture.loop, timeout_sec);
            if (wait_result != 0) {
                set_error(&capture, "timed out waiting for a PipeWire frame");
                break;
            }
        }
        if (capture.got_frame)
            result = 0;
        else if (result >= 0)
            result = -EIO;
    }
    pw_thread_loop_unlock(capture.loop);
    pw_thread_loop_stop(capture.loop);

done:
    if (result != 0 && capture.error[0] == '\0') {
        if (result < 0)
            snprintf(capture.error, sizeof(capture.error),
                     "PipeWire capture failed: %s", spa_strerror(result));
        else
            snprintf(capture.error, sizeof(capture.error),
                     "PipeWire capture failed");
    }
    if (error != NULL && error_size > 0) {
        snprintf(error, error_size, "%s",
                 capture.error[0] != '\0' ? capture.error : "unknown PipeWire error");
    }
    destroy_capture(&capture);
    if (!remote_owned)
        close(fd);
    return result;
}
