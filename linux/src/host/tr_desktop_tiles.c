#include "tr_desktop_tiles.h"

#include <stdlib.h>
#include <string.h>

static uint32_t smaller(uint32_t a, uint32_t b) {
    return a < b ? a : b;
}

void tr_desktop_tiles_update(tr_desktop_tiles_t *tiles, const tr_frame_t *frame, uint64_t now_ms) {
    bool bgr = frame->drm_format == TR_DRM_FORMAT_XRGB8888 || frame->drm_format == TR_DRM_FORMAT_ARGB8888;
    bool rgb = frame->drm_format == TR_DRM_FORMAT_XBGR8888 || frame->drm_format == TR_DRM_FORMAT_ABGR8888;
    uint32_t width = frame->width, height = frame->height;
    if (frame->is_dmabuf || frame->hdr || !frame->shm_data || (!bgr && !rgb) ||
        !width || !height || width > TR_DESKTOP_MAX_WIDTH || height > TR_DESKTOP_MAX_HEIGHT ||
        frame->stride < width * 4 || frame->shm_size < (size_t)frame->stride * height) {
        tiles->width = 0;
        return;
    }
    bool reset = tiles->width != width || tiles->height != height || tiles->source != frame->source_cap ||
                 tiles->swap_red_blue != bgr;
    if (reset) {
        uint8_t *pixels = realloc(tiles->pixels, (size_t)width * height * 4);
        if (!pixels) {
            tiles->width = 0;
            return;
        }
        tiles->pixels = pixels;
        tiles->width = width;
        tiles->height = height;
        tiles->source = frame->source_cap;
        tiles->swap_red_blue = bgr;
    }
    uint32_t revision = tiles->revision + 1;
    unsigned tile = 0;
    for (unsigned y = 0; y < height; y += TR_DESKTOP_TILE_EDGE) {
        for (unsigned x = 0; x < width; x += TR_DESKTOP_TILE_EDGE, ++tile) {
            size_t row_size = smaller(width - x, TR_DESKTOP_TILE_EDGE) * 4;
            unsigned bottom = smaller(height, y + TR_DESKTOP_TILE_EDGE);
            for (unsigned row = y; row < bottom; ++row) {
                unsigned source_row = frame->y_invert ? height - 1 - row : row;
                const uint8_t *source = frame->shm_data + (size_t)source_row * frame->stride + x * 4;
                uint8_t *saved = tiles->pixels + ((size_t)row * width + x) * 4;
                if (reset || memcmp(saved, source, row_size)) {
                    memcpy(saved, source, row_size);
                    tiles->revisions[tile] = revision;
                    tiles->revision = revision;
                    tiles->changed_ms = now_ms;
                    tiles->tile_changed_ms[tile] = now_ms;
                    tiles->settled[tile] = false;
                }
            }
        }
    }
}

static void write_u32(uint8_t *out, uint32_t n) {
    for (unsigned i = 0; i < 4; ++i) out[i] = (uint8_t)(n >> (8 * i));
}

/* Header: width, height, revision, count.
 * A record contains the tile index followed by RGB pixels. Bit 31 marks a
 * moving tile with no pixel payload, so the browser can show the video there.
 */
uint8_t *tr_desktop_tiles_batch(tr_desktop_tiles_t *tiles, uint32_t since, size_t *size,
                                 bool independent, uint64_t now_ms) {
    *size = 0;
    unsigned width = tiles->width, height = tiles->height;
    if (!width) return NULL;
    uint32_t next_revision = tiles->revision + 1;
    unsigned tile = 0, count = 0;
    size_t length = 16;
    for (unsigned y = 0; y < height; y += TR_DESKTOP_TILE_EDGE) {
        for (unsigned x = 0; x < width; x += TR_DESKTOP_TILE_EDGE, ++tile) {
            if (independent && !tiles->settled[tile] && now_ms - tiles->tile_changed_ms[tile] >= 750) {
                tiles->settled[tile] = true;
                tiles->revisions[tile] = next_revision;
                tiles->revision = next_revision;
            }
            if (tiles->revisions[tile] <= since) continue;
            length += 4;
            if (!independent || tiles->settled[tile])
                length += 3 * smaller(width - x, TR_DESKTOP_TILE_EDGE) * smaller(height - y, TR_DESKTOP_TILE_EDGE);
            ++count;
        }
    }
    if (!count) return NULL;
    uint8_t *batch = malloc(length);
    if (!batch) return NULL;
    write_u32(batch, width);
    write_u32(batch + 4, height);
    write_u32(batch + 8, tiles->revision);
    write_u32(batch + 12, count);
    uint8_t *out = batch + 16;
    tile = 0;
    unsigned red = tiles->swap_red_blue ? 2 : 0;
    for (unsigned y = 0; y < height; y += TR_DESKTOP_TILE_EDGE) {
        for (unsigned x = 0; x < width; x += TR_DESKTOP_TILE_EDGE, ++tile) {
            if (tiles->revisions[tile] <= since) continue;
            bool moving = independent && !tiles->settled[tile];
            write_u32(out, moving ? tile | UINT32_C(0x80000000) : tile);
            out += 4;
            if (moving) continue;
            unsigned right = smaller(width, x + TR_DESKTOP_TILE_EDGE);
            unsigned bottom = smaller(height, y + TR_DESKTOP_TILE_EDGE);
            for (unsigned row = y; row < bottom; ++row) {
                const uint8_t *pixel = tiles->pixels + ((size_t)row * width + x) * 4;
                for (unsigned col = x; col < right; ++col, pixel += 4) {
                    *out++ = pixel[red];
                    *out++ = pixel[1];
                    *out++ = pixel[2 - red];
                }
            }
        }
    }
    *size = length;
    return batch;
}
