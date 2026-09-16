#ifndef LAMHA_PIPEWIRE_H
#define LAMHA_PIPEWIRE_H

#include <stddef.h>
#include <stdint.h>

// lamha_pw_capture_one runs a PipeWire stream until one video frame has been
// delivered to lamhaPipewireFrame, or timeout_sec expires. The PipeWire
// connection takes ownership of fd and closes it during teardown.
int lamha_pw_capture_one(int fd, uint32_t node_id, uintptr_t handle,
                         int timeout_sec, char *error, size_t error_size);

#endif
