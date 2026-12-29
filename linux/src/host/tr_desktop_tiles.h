#ifndef TR_DESKTOP_TILES_H
#define TR_DESKTOP_TILES_H

#include "tr_capture.h"

#define TR_DESKTOP_TILE_EDGE 128u
#define TR_DESKTOP_MAX_WIDTH 4096u
#define TR_DESKTOP_MAX_HEIGHT 2160u
#define TR_DESKTOP_MAX_TILES 544u

typedef struct {
    uint8_t *pixels;
    tr_capture_t *source;
    uint32_t width, height, revision;
    uint32_t revisions[TR_DESKTOP_MAX_TILES];
    uint64_t changed_ms;
    uint64_t tile_changed_ms[TR_DESKTOP_MAX_TILES];
    bool settled[TR_DESKTOP_MAX_TILES];
    bool swap_red_blue;
} tr_desktop_tiles_t;

void tr_desktop_tiles_update(tr_desktop_tiles_t *tiles, const tr_frame_t *frame, uint64_t now_ms);
uint8_t *tr_desktop_tiles_batch(tr_desktop_tiles_t *tiles, uint32_t since, size_t *size,
                                 bool independent, uint64_t now_ms);

#endif
