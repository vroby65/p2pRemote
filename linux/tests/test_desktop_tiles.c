#include "host/tr_desktop_tiles.h"
#include <assert.h>
#include <stdlib.h>
#include <string.h>

int main(void) {
    tr_desktop_tiles_t tiles = {0};
    uint8_t pixels[4 * 129] = {0};
    tr_frame_t frame = {
        .width = 129, .height = 1, .stride = sizeof(pixels),
        .shm_size = sizeof(pixels), .shm_data = pixels, .drm_format = TR_DRM_FORMAT_XRGB8888,
    };
    pixels[0] = 9;
    pixels[2] = 7;
    tr_desktop_tiles_update(&tiles, &frame, 100);
    size_t size;
    uint8_t *batch = tr_desktop_tiles_batch(&tiles, 0, &size);
    assert(batch && size == 16 + 4 + 128 * 3 + 4 + 3);
    assert(batch[12] == 2 && batch[20] == 7 && batch[22] == 9);
    free(batch);

    uint32_t previous = tiles.revision;
    tr_desktop_tiles_update(&tiles, &frame, 200);
    assert(tiles.revision == previous && tiles.changed_ms == 100);
    pixels[128 * 4 + 1] = 93;
    tr_desktop_tiles_update(&tiles, &frame, 300);
    batch = tr_desktop_tiles_batch(&tiles, previous, &size);
    assert(batch && size == 23 && batch[12] == 1 && batch[16] == 1 && batch[21] == 93);
    free(batch);

    previous = tiles.revision;
    frame.width = 1;
    tr_desktop_tiles_update(&tiles, &frame, 400);
    batch = tr_desktop_tiles_batch(&tiles, previous, &size);
    assert(batch && size == 23 && batch[0] == 1 && batch[12] == 1);
    free(batch);
    free(tiles.pixels);
}
