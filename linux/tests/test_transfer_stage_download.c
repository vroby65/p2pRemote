#include "tr_input.h"
#include "transfer/tr_transfer.h"
#include "transfer/tr_transfer_internal.h"

#undef NDEBUG
#include <assert.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

int main(void) {
    char home_template[] = "/tmp/tr-stage-download-XXXXXX";
    char *home = mkdtemp(home_template);
    assert(home != NULL);
    assert(setenv("HOME", home, 1) == 0);

    assert(setenv("P2PREMOTE_CONFIG_DIR", home, 1) == 0);
    char p2p_drops[1024], p2p_parent[1024], original[1024];
    tr_transfer_ensure_staging_dir(p2p_drops, sizeof(p2p_drops));
    snprintf(p2p_parent, sizeof(p2p_parent), "%s/.cache/p2pRemote", home);
    snprintf(original, sizeof(original), "%s/.cache/tailremote", home);
    assert(strstr(p2p_drops, "/.cache/p2pRemote/drops") != NULL);
    assert(access(original, F_OK) != 0);
    assert(rmdir(p2p_drops) == 0 && rmdir(p2p_parent) == 0);
    assert(unsetenv("P2PREMOTE_CONFIG_DIR") == 0);

    tr_transfer_t *transfer = tr_transfer_create();
    assert(transfer != NULL);
    static const uint8_t png_bytes[] = {0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x01, 0x02};
    char token[65] = {0};
    char name[256] = {0};
    assert(tr_transfer_stage_download_data(transfer, png_bytes, sizeof(png_bytes),
                                           "clipboard-image.png", token, sizeof(token),
                                           name, sizeof(name)));
    assert(strcmp(name, "clipboard-image.png") == 0);
    assert(strlen(token) == 64);

    /* Also verify tr_transfer_encode_clipboard encodes image/png as a 0x13 download frame. */
    size_t frame_len = 0;
    uint8_t *frame = tr_transfer_encode_clipboard(transfer, "image/png",
                                                  png_bytes, sizeof(png_bytes), &frame_len);
    assert(frame != NULL && frame_len > 15 && frame[0] == 0x13 && frame[1] == 1 && frame[2] == 0);
    free(frame);

    tr_transfer_destroy(transfer);
    char drops[1024], tailremote[1024], cache[1024];
    snprintf(drops, sizeof(drops), "%s/.cache/tailremote/drops", home);
    snprintf(tailremote, sizeof(tailremote), "%s/.cache/tailremote", home);
    snprintf(cache, sizeof(cache), "%s/.cache", home);
    char cmd[1200];
    snprintf(cmd, sizeof(cmd), "rm -rf '%s'", home);
    assert(system(cmd) == 0);
    puts("test_transfer_stage_download: PASS");
    return 0;
}
