#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include "tr_capture_x11.h"
#include "tr_capture_x11_virtual.h"
#include "tr_capture_internal.h"
#include "tr_cursor_hash.h"

#include <errno.h>
#include <math.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#ifdef P2PREMOTE_HAS_XDAMAGE
#include <X11/extensions/Xdamage.h>
#endif
#include <X11/extensions/Xfixes.h>
#include <X11/extensions/Xrandr.h>
#include <X11/extensions/XShm.h>
#include <sys/ipc.h>
#include <sys/shm.h>
#include <poll.h>
#include <stdio.h>
#include <stdlib.h>
#include <time.h>
#include <unistd.h>

typedef struct {
    Display *display;
    Window root;
    tr_display_t output;
    bool fixes;
    uint8_t *pixels;
    size_t pixels_size;
    bool try_shm;
    bool shm_attached;
    XImage *shm_image;
    XShmSegmentInfo shm;
    uint8_t *previous_pixels;
    size_t previous_pixels_size;
    int previous_width;
    int previous_height;
    bool damage;
    int damage_event_base;
#ifdef P2PREMOTE_HAS_XDAMAGE
    Damage damage_id;
#endif
    bool cursor_known;
    int cursor_x;
    int cursor_y;
    int cursor_w;
    int cursor_h;
    unsigned long cursor_serial;
    unsigned long shape_serial;
    uint8_t cursor_shape;
    bool has_cursor_shape;
    bool cursor_shape_dirty;
    bool cursor_table_loaded;
    tr_cursor_hash_t *cursor_table;
} x11_capture_t;

static pthread_once_t x11_once = PTHREAD_ONCE_INIT;
static void init_x11(void) { (void)XInitThreads(); }

bool tr_capture_is_x11(void) {
    const char *backend = getenv("P2PREMOTE_BACKEND");
    if (backend && strcmp(backend, "x11") == 0) return true;
    if (backend && strcmp(backend, "wayland") == 0) return false;
    const char *display = getenv("DISPLAY");
    const char *wayland = getenv("WAYLAND_DISPLAY");
    const char *session = getenv("XDG_SESSION_TYPE");
    return (session && strcmp(session, "x11") == 0) ||
           (display && display[0] && (!wayland || !wayland[0]));
}

static Display *open_display(void) {
    pthread_once(&x11_once, init_x11);
    return tr_x11_open_display(NULL);
}

static int32_t randr_monitor_refresh_hz(Display *dpy, XRRScreenResources *res,
                                        const XRRMonitorInfo *m) {
    if (!dpy || !res || !m || m->noutput <= 0 || !m->outputs) return 0;
    int32_t hz = 0;
    XRROutputInfo *oi = XRRGetOutputInfo(dpy, res, m->outputs[0]);
    if (oi && oi->crtc != None) {
        XRRCrtcInfo *ci = XRRGetCrtcInfo(dpy, res, oi->crtc);
        if (ci && ci->mode != None) {
            for (int j = 0; j < res->nmode; ++j) {
                const XRRModeInfo *mode = &res->modes[j];
                if (mode->id == ci->mode && mode->hTotal > 0 && mode->vTotal > 0 &&
                    mode->dotClock > 0) {
                    double rate = (double)mode->dotClock /
                                  ((double)mode->hTotal * (double)mode->vTotal);
                    if (mode->modeFlags & RR_DoubleScan) rate /= 2.0;
                    if (mode->modeFlags & RR_Interlace) rate *= 2.0;
                    if (rate >= 1.0 && rate <= 1000.0) hz = (int32_t)lround(rate);
                    break;
                }
            }
        }
        if (ci) XRRFreeCrtcInfo(ci);
    }
    if (oi) XRRFreeOutputInfo(oi);
    return hz;
}

static int list_displays(Display *dpy, tr_display_t *out, int max_out) {
    int count = 0, major = 1, minor = 5;
    Window root = DefaultRootWindow(dpy);
    if (XRRQueryVersion(dpy, &major, &minor) &&
        (major > 1 || (major == 1 && minor >= 5))) {
        int n = 0;
        XRRMonitorInfo *monitors = XRRGetMonitors(dpy, root, True, &n);
        XRRScreenResources *res = monitors && n > 0 ? XRRGetScreenResourcesCurrent(dpy, root) : NULL;
        for (int i = 0; monitors && i < n && count < max_out; ++i) {
            XRRMonitorInfo *m = &monitors[i];
            if (m->width <= 0 || m->height <= 0) continue;
            char *name = XGetAtomName(dpy, m->name);
            tr_display_t *o = &out[count++];
            memset(o, 0, sizeof(*o));
            snprintf(o->id, sizeof(o->id), "%s", name ? name : "x11-monitor");
            snprintf(o->name, sizeof(o->name), "%s", o->id);
            if (name) XFree(name);
            o->x = m->x; o->y = m->y;
            o->width = m->width; o->height = m->height;
            o->refresh_hz = randr_monitor_refresh_hz(dpy, res, m);
            o->scale = 1.0f;
            o->primary = m->primary;
        }
        if (res) XRRFreeScreenResources(res);
        if (monitors) XRRFreeMonitors(monitors);
    }
    if (!count) {
        XWindowAttributes a;
        if (!XGetWindowAttributes(dpy, root, &a)) return -1;
        memset(out, 0, sizeof(*out));
        snprintf(out->id, sizeof(out->id), "x11-screen-%d", DefaultScreen(dpy));
        snprintf(out->name, sizeof(out->name), "X11 screen %d", DefaultScreen(dpy));
        out->width = a.width; out->height = a.height;
        out->scale = 1.0f;
        out->primary = true;
        return 1;
    }
    bool primary = false;
    for (int i = 0; i < count; ++i) primary |= out[i].primary;
    if (!primary) out[0].primary = true;
    return count;
}

int tr_capture_x11_list_displays(tr_display_t *out, int max_out) {
    if (!out || max_out <= 0) return -1;
    Display *dpy = open_display();
    if (!dpy) return -1;
    int n = list_displays(dpy, out, max_out);
    tr_x11_close_display(dpy);
    if (n >= 0 && n < max_out) n += tr_x11_virtual_list(out + n, max_out - n);
    return n;
}

static bool select_output(tr_capture_t *cap, x11_capture_t *x) {
    if (tr_x11_virtual_id(cap->display_id)) {
        int n = tr_x11_virtual_list(&x->output, 1);
        return n == 1 && strcmp(x->output.id, cap->display_id) == 0;
    }
    tr_display_t displays[TR_MAX_OUTPUTS];
    int n = list_displays(x->display, displays, TR_MAX_OUTPUTS);
    for (int i = 0; i < n; ++i) {
        if ((cap->display_id[0] && strcmp(cap->display_id, displays[i].id) == 0) ||
            (!cap->display_id[0] && displays[i].primary)) {
            x->output = displays[i];
            return true;
        }
    }
    return false;
}

bool tr_capture_x11_open(tr_capture_t *cap) {
    x11_capture_t *x = calloc(1, sizeof(*x));
    if (!x) return false;
    x->display = tr_x11_open_display(cap->display_id);
    if (!x->display) {
        fprintf(stderr, "[capture] cannot open X11 DISPLAY (check DISPLAY/XAUTHORITY)\n");
        free(x);
        return false;
    }
    x->root = DefaultRootWindow(x->display);
    x->try_shm = XShmQueryExtension(x->display);
    x->shm.shmid = -1;
    int event_base, error_base;
    x->fixes = XFixesQueryExtension(x->display, &event_base, &error_base);
    if (!select_output(cap, x)) {
        fprintf(stderr, "[capture] X11 output not found: %s\n", cap->display_id);
        tr_x11_close_display(x->display);
        free(x);
        return false;
    }
#ifdef P2PREMOTE_HAS_XDAMAGE
    int damage_error = 0;
    x->damage = XDamageQueryExtension(x->display, &x->damage_event_base, &damage_error) != 0;
    if (x->damage) {
        x->damage_id = XDamageCreate(x->display, x->root, XDamageReportNonEmpty);
        if (!x->damage_id) {
            x->damage = false;
        } else {
            XSync(x->display, False);
        }
    }
#endif
    if (!x->damage) {
        fprintf(stderr, "[capture] X11 DAMAGE unavailable, using frame diffs\n");
    }
    cap->x11 = x;
    return true;
}

/* SHM and target probing share a permanent per-connection error dispatcher;
 * never swap Xlib's process-global handler while capture threads are running. */

static void release_shm(x11_capture_t *x) {
    if (x->shm_attached) {
        XShmDetach(x->display, &x->shm);
        XSync(x->display, False);
        x->shm_attached = false;
    }
    if (x->shm_image) {
        x->shm_image->data = NULL;
        XDestroyImage(x->shm_image);
        x->shm_image = NULL;
    }
    if (x->shm.shmaddr && x->shm.shmaddr != (char *)-1)
        shmdt(x->shm.shmaddr);
    if (x->shm.shmid >= 0) shmctl(x->shm.shmid, IPC_RMID, NULL);
    memset(&x->shm, 0, sizeof(x->shm));
    x->shm.shmid = -1;
}

static bool prepare_shm(x11_capture_t *x, int width, int height) {
    if (!x->try_shm) return false;
    if (x->shm_image && x->shm_image->width == width && x->shm_image->height == height)
        return true;
    release_shm(x);
    x->shm_image = XShmCreateImage(x->display, DefaultVisual(x->display, DefaultScreen(x->display)),
                                  (unsigned)DefaultDepth(x->display, DefaultScreen(x->display)),
                                  ZPixmap, NULL, &x->shm, (unsigned)width, (unsigned)height);
    if (!x->shm_image) goto fail;
    size_t size = (size_t)x->shm_image->bytes_per_line * height;
    x->shm.shmid = shmget(IPC_PRIVATE, size, IPC_CREAT | 0600);
    if (x->shm.shmid < 0) goto fail;
    x->shm.shmaddr = shmat(x->shm.shmid, NULL, 0);
    if (x->shm.shmaddr == (char *)-1) goto fail;
    x->shm_image->data = x->shm.shmaddr;
    x->shm.readOnly = False;
    XSync(x->display, False);
    if (!tr_x11_error_trap_begin(x->display)) goto fail;
    Bool attached = XShmAttach(x->display, &x->shm);
    bool failed = !tr_x11_error_trap_end(x->display);
    if (!attached || failed) goto fail;
    x->shm_attached = true;
    /* The segment disappears even if the process crashes; server/client
     * attachments keep it alive until both have detached. */
    if (shmctl(x->shm.shmid, IPC_RMID, NULL) == 0) x->shm.shmid = -1;
    fprintf(stderr, "[capture] X11 MIT-SHM enabled (%dx%d)\n", width, height);
    return true;
fail:
    release_shm(x);
    x->try_shm = false;
    fprintf(stderr, "[capture] X11 MIT-SHM unavailable, using XGetImage\n");
    return false;
}

void tr_capture_x11_close(tr_capture_t *cap) {
    x11_capture_t *x = cap->x11;
    if (!x) return;
#ifdef P2PREMOTE_HAS_XDAMAGE
    if (x->damage && x->damage_id) XDamageDestroy(x->display, x->damage_id);
#endif
    release_shm(x);
    free(x->pixels);
    free(x->previous_pixels);
    free(x->cursor_table);
    tr_x11_close_display(x->display);
    free(x);
    cap->x11 = NULL;
}

static int64_t now_us(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (int64_t)ts.tv_sec * 1000000 + ts.tv_nsec / 1000;
}

static uint8_t component(unsigned long pixel, unsigned long mask) {
    if (!mask) return 0;
    while (!(mask & 1)) { mask >>= 1; pixel >>= 1; }
    return (uint8_t)(((pixel & mask) * 255ul) / mask);
}

static bool x11_cursor_name_to_shape(const char *name, uint8_t *shape_out) {
    if (!name || !name[0] || !shape_out) return false;
    static const struct { const char *name; uint8_t shape; } map[] = {
        {"default", 0}, {"left_ptr", 0}, {"arrow", 0}, {"top_left_arrow", 0},
        {"none", 1}, {"blank", 1},
        {"text", 2}, {"xterm", 2}, {"ibeam", 2},
        {"pointer", 3}, {"hand", 3}, {"hand1", 3}, {"hand2", 3}, {"pointing_hand", 3},
        {"ew-resize", 4}, {"col-resize", 4}, {"sb_h_double_arrow", 4}, {"h_double_arrow", 4},
        {"e-resize", 4}, {"w-resize", 4}, {"left_side", 4}, {"right_side", 4},
        {"ns-resize", 5}, {"row-resize", 5}, {"sb_v_double_arrow", 5}, {"v_double_arrow", 5},
        {"n-resize", 5}, {"s-resize", 5}, {"top_side", 5}, {"bottom_side", 5},
        {"nwse-resize", 6}, {"nw-resize", 6}, {"se-resize", 6}, {"bd_double_arrow", 6},
        {"top_left_corner", 6}, {"bottom_right_corner", 6}, {"size_fdiag", 6},
        {"nesw-resize", 7}, {"ne-resize", 7}, {"sw-resize", 7}, {"fd_double_arrow", 7},
        {"top_right_corner", 7}, {"bottom_left_corner", 7}, {"size_bdiag", 7},
        {"move", 8}, {"all-scroll", 8}, {"fleur", 8}, {"size_all", 8},
        {"wait", 9}, {"watch", 9},
        {"progress", 10}, {"left_ptr_watch", 10}, {"half-busy", 10},
        {"crosshair", 11}, {"cross", 11}, {"tcross", 11}, {"plus", 11},
        {"not-allowed", 12}, {"no-drop", 12}, {"crossed_circle", 12}, {"pirate", 12},
        {"grab", 13}, {"openhand", 13},
        {"grabbing", 14}, {"closedhand", 14}, {"dnd-move", 14},
    };
    for (size_t i = 0; i < sizeof(map) / sizeof(map[0]); ++i) {
        if (strcmp(name, map[i].name) == 0) {
            *shape_out = map[i].shape;
            return true;
        }
    }
    return false;
}

static bool classify_xfixes_cursor(x11_capture_t *x, const XFixesCursorImage *cursor,
                                   uint8_t *shape_out) {
    if (!x || !cursor || !shape_out) return false;
    if (cursor->name && x11_cursor_name_to_shape(cursor->name, shape_out)) return true;
    if (cursor->width == 0 || cursor->height == 0 ||
        cursor->width > 512 || cursor->height > 512 || !cursor->pixels) {
        *shape_out = 1; /* none */
        return true;
    }
    bool any_visible = false;
    size_t count = (size_t)cursor->width * (size_t)cursor->height;
    uint8_t *bgra = malloc(count * 4u);
    if (!bgra) return false;
    for (size_t i = 0; i < count; ++i) {
        unsigned long p = cursor->pixels[i];
        uint8_t a = (uint8_t)((p >> 24) & 0xffu);
        if (a != 0) any_visible = true;
        bgra[i * 4u + 0] = (uint8_t)(p & 0xffu);
        bgra[i * 4u + 1] = (uint8_t)((p >> 8) & 0xffu);
        bgra[i * 4u + 2] = (uint8_t)((p >> 16) & 0xffu);
        bgra[i * 4u + 3] = a;
    }
    if (!any_visible) {
        free(bgra);
        *shape_out = 1; /* none */
        return true;
    }
    if (!x->cursor_table_loaded) {
        x->cursor_table_loaded = true;
        x->cursor_table = calloc(1, sizeof(*x->cursor_table));
        if (x->cursor_table) {
            tr_cursor_theme_t theme;
            tr_cursor_theme_settings(&theme);
            tr_cursor_hash_load(x->cursor_table, &theme);
        }
    }
    uint8_t shape = 0;
    if (x->cursor_table && x->cursor_table->count > 0) {
        shape = tr_cursor_bitmap_match(x->cursor_table, bgra, count * 4u,
                                       cursor->width, cursor->height,
                                       (uint32_t)cursor->width * 4u, true, false, NULL);
    }
    free(bgra);
    *shape_out = shape < TR_CURSOR_SHAPE_COUNT ? shape : 0;
    return true;
}

static bool update_cursor_shape(x11_capture_t *x, const XFixesCursorImage *cursor) {
    if (!x || !cursor) return false;
    if (x->has_cursor_shape && cursor->cursor_serial == x->shape_serial) return false;
    uint8_t shape = 0;
    if (!classify_xfixes_cursor(x, cursor, &shape)) return false;
    bool changed = !x->has_cursor_shape || shape != x->cursor_shape;
    x->shape_serial = cursor->cursor_serial;
    x->cursor_shape = shape;
    x->has_cursor_shape = true;
    if (changed) x->cursor_shape_dirty = true;
    return changed;
}

static void composite_cursor(x11_capture_t *x, uint8_t *pixels, size_t stride,
                             int width, int height) {
    if (!x->fixes) return;
    XFixesCursorImage *cursor = XFixesGetCursorImage(x->display);
    if (!cursor) return;
    (void)update_cursor_shape(x, cursor);
    int left = cursor->x - cursor->xhot - x->output.x;
    int top = cursor->y - cursor->yhot - x->output.y;
    for (int y = 0; y < cursor->height; ++y) {
        int dy = top + y;
        if (dy < 0 || dy >= height) continue;
        for (int col = 0; col < cursor->width; ++col) {
            int dx = left + col;
            if (dx < 0 || dx >= width) continue;
            unsigned long p = cursor->pixels[(size_t)y * cursor->width + col];
            unsigned int a = (p >> 24) & 255;
            uint8_t *dst = pixels + (size_t)dy * stride + (size_t)dx * 4;
            /* XFixes returns premultiplied ARGB in native unsigned longs. */
            for (int c = 0; c < 3; ++c) {
                unsigned int v = ((p >> (c * 8)) & 255) + (dst[c] * (255 - a) + 127) / 255;
                dst[c] = (uint8_t)(v > 255 ? 255 : v);
            }
        }
    }
    XFree(cursor);
}

static bool capture_frame(tr_capture_t *cap, x11_capture_t *x) {
    XWindowAttributes a;
    XImage *image = NULL;
    int left = x->output.x, top = x->output.y;
    /* Do not grab the X server on the per-frame path: that freezes input,
     * clipboard watchers and unrelated clients at 60-240 Hz. Catch RandR
     * races with the per-display error trap and retry on the next frame. */
    if (!XGetWindowAttributes(x->display, x->root, &a)) return false;
    if (left < 0 || top < 0) return true;
    int width = x->output.width < a.width - left ? x->output.width : a.width - left;
    int height = x->output.height < a.height - top ? x->output.height : a.height - top;
    if (width <= 0 || height <= 0 || a.visual->class != TrueColor) return true;
    if (x->try_shm && (!x->shm_attached || !x->shm_image ||
                       x->shm_image->width != width || x->shm_image->height != height)) {
        (void)prepare_shm(x, width, height);
    }
    if (!tr_x11_error_trap_begin(x->display)) return true;
    if (x->shm_attached && x->shm_image &&
        x->shm_image->width == width && x->shm_image->height == height &&
        XShmGetImage(x->display, x->root, x->shm_image, left, top, AllPlanes)) {
        image = x->shm_image;
    }
    if (!image)
        image = XGetImage(x->display, x->root, left, top, (unsigned)width,
                          (unsigned)height, AllPlanes, ZPixmap);
    bool no_errors = tr_x11_error_trap_end(x->display);
    if (!no_errors) {
        if (image && image != x->shm_image) XDestroyImage(image);
        if (x->shm_attached || x->shm_image) release_shm(x);
        return true;
    }
    if (!image) return true;

    uint8_t *frame_pixels = NULL;
    size_t frame_stride = 0;
    size_t frame_size = 0;
    if (image->bits_per_pixel == 32 && image->byte_order == LSBFirst &&
        image->red_mask == 0xff0000 && image->green_mask == 0xff00 && image->blue_mask == 0xff &&
        image->bytes_per_line >= width * 4) {
        /* Zero-copy fast path: emit XImage/MIT-SHM buffer directly. */
        frame_pixels = (uint8_t *)image->data;
        frame_stride = (size_t)image->bytes_per_line;
        frame_size = frame_stride * (size_t)height;
    } else {
        size_t size = (size_t)width * (size_t)height * 4;
        if (size > x->pixels_size) {
            uint8_t *pixels = realloc(x->pixels, size);
            if (!pixels) {
                if (image != x->shm_image) XDestroyImage(image);
                return false;
            }
            x->pixels = pixels;
            x->pixels_size = size;
        }
        for (int y = 0; y < height; ++y) {
            for (int col = 0; col < width; ++col) {
                unsigned long p = XGetPixel(image, col, y);
                uint8_t *dst = x->pixels + ((size_t)y * (size_t)width + (size_t)col) * 4;
                dst[0] = component(p, image->blue_mask);
                dst[1] = component(p, image->green_mask);
                dst[2] = component(p, image->red_mask);
                dst[3] = 255;
            }
        }
        frame_pixels = x->pixels;
        frame_stride = (size_t)width * 4;
        frame_size = size;
    }
    if (atomic_load(&cap->show_cursor)) {
        composite_cursor(x, frame_pixels, frame_stride, width, height);
    } else if (x->fixes && !x->has_cursor_shape) {
        XFixesCursorImage *cursor = XFixesGetCursorImage(x->display);
        if (cursor) {
            (void)update_cursor_shape(x, cursor);
            XFree(cursor);
        }
    }
    const bool settle = atomic_exchange(&cap->settle_req, false);
    const bool cursor_dirty = atomic_exchange(&cap->cursor_dirty, false);
    const bool shape_dirty = x->cursor_shape_dirty;
    if (!settle && !cursor_dirty && !shape_dirty && x->previous_width == width &&
        x->previous_height == height && x->previous_pixels &&
        x->previous_pixels_size == frame_size &&
        memcmp(x->previous_pixels, frame_pixels, frame_size) == 0) {
        if (image != x->shm_image) XDestroyImage(image);
        return true;
    }
    x->cursor_shape_dirty = false;
    if (frame_size > x->previous_pixels_size) {
        uint8_t *previous = realloc(x->previous_pixels, frame_size);
        if (!previous) {
            if (image != x->shm_image) XDestroyImage(image);
            return false;
        }
        x->previous_pixels = previous;
    }
    memcpy(x->previous_pixels, frame_pixels, frame_size);
    x->previous_pixels_size = frame_size;
    x->previous_width = width;
    x->previous_height = height;
    tr_frame_t frame = {
        .source_cap = cap,
        .width = (uint32_t)width, .height = (uint32_t)height,
        .stride = (uint32_t)frame_stride, .drm_format = TR_DRM_FORMAT_XRGB8888,
        .dmabuf_fd = -1, .shm_data = frame_pixels, .shm_size = frame_size,
        .pts_us = now_us(), .is_settle = settle,
        .has_cursor_shape = x->has_cursor_shape,
        .cursor_shape = x->cursor_shape,
    };
    cap->on_frame(&frame, cap->userdata);
    if (image != x->shm_image) XDestroyImage(image);
    return true;
}

static bool cursor_state_changed(x11_capture_t *x, bool show_cursor) {
    if (!x->fixes) return false;
    XFixesCursorImage *cursor = XFixesGetCursorImage(x->display);
    if (!cursor) return false;
    bool shape_changed = update_cursor_shape(x, cursor);
    bool geom_changed = !x->cursor_known || cursor->x != x->cursor_x ||
                        cursor->y != x->cursor_y || cursor->width != x->cursor_w ||
                        cursor->height != x->cursor_h ||
                        cursor->cursor_serial != x->cursor_serial;
    x->cursor_known = true;
    x->cursor_x = cursor->x;
    x->cursor_y = cursor->y;
    x->cursor_w = cursor->width;
    x->cursor_h = cursor->height;
    x->cursor_serial = cursor->cursor_serial;
    XFree(cursor);
    return show_cursor ? (geom_changed || shape_changed) : shape_changed;
}

static bool same_output(const tr_display_t *a, const tr_display_t *b) {
    return strcmp(a->id, b->id) == 0 && a->x == b->x && a->y == b->y &&
           a->width == b->width && a->height == b->height;
}

void *tr_capture_x11_thread(void *arg) {
    tr_capture_t *cap = arg;
    x11_capture_t *x = cap->x11;
    int64_t now = now_us();
    int64_t next_outputs = now + 1000000;
    int64_t next_fallback = now;
    int64_t next_cursor = now;
    bool need_capture = true;

    while (!atomic_load(&cap->stop_req)) {
        int fps = atomic_load(&cap->target_fps);
        if (fps <= 0) fps = 60;
        if (fps > 240) fps = 240;
        int64_t interval = 1000000 / fps;
#ifdef P2PREMOTE_HAS_XDAMAGE
        while (x->damage && XPending(x->display) > 0) {
            XEvent ev;
            XNextEvent(x->display, &ev);
            if (ev.type == x->damage_event_base + XDamageNotify) {
                XDamageNotifyEvent *damage = (XDamageNotifyEvent *)&ev;
                XDamageSubtract(x->display, damage->damage, None, None);
                need_capture = true;
            }
        }
        if (x->damage) XFlush(x->display);
#endif
        now = now_us();
        if (now >= next_outputs) {
            tr_display_t previous = x->output;
            if (!select_output(cap, x)) break;
            if (!same_output(&previous, &x->output)) {
                need_capture = true;
                x->cursor_known = false;
            }
            next_outputs = now + 1000000;
        }

        const bool show_cursor = atomic_load(&cap->show_cursor);
        const bool cursor_poll = x->fixes && (x->damage || !show_cursor);
        const bool periodic_capture = !x->damage || (show_cursor && !x->fixes);
        const int64_t cursor_interval = show_cursor ? interval : 50000;
        if (periodic_capture) {
            if (now >= next_fallback) {
                need_capture = true;
                next_fallback += interval;
                if (next_fallback < now) next_fallback = now + interval;
            }
        }
        if (cursor_poll && now >= next_cursor) {
            if (cursor_state_changed(x, show_cursor)) need_capture = true;
            next_cursor = now + cursor_interval;
        }

        if (need_capture) {
            if (!capture_frame(cap, x)) break;
            need_capture = false;
        }

        now = now_us();
        int64_t deadline = next_outputs;
        if (periodic_capture && next_fallback < deadline) deadline = next_fallback;
        if (cursor_poll && next_cursor < deadline) deadline = next_cursor;
        int timeout_ms = -1;
        if (deadline > now) {
            int64_t remaining = deadline - now;
            timeout_ms = (int)((remaining + 999) / 1000);
        } else {
            timeout_ms = 0;
        }

        struct pollfd pfds[2];
        nfds_t nfds = 0;
        pfds[nfds].fd = cap->wake_fd;
        pfds[nfds].events = POLLIN;
        pfds[nfds].revents = 0;
        nfds++;
        if (x->damage) {
            pfds[nfds].fd = ConnectionNumber(x->display);
            pfds[nfds].events = POLLIN;
            pfds[nfds].revents = 0;
            nfds++;
        }
        int poll_rc = poll(pfds, nfds, timeout_ms);
        if (poll_rc < 0) {
            if (errno == EINTR) continue;
            break;
        }
        if (pfds[0].revents & POLLIN) {
            uint64_t value;
            ssize_t ignored = read(cap->wake_fd, &value, sizeof(value));
            (void)ignored;
            need_capture = true;
        }
        if (x->damage && (pfds[1].revents & (POLLERR | POLLHUP | POLLNVAL))) break;
    }
    tr_capture_x11_close(cap);
    atomic_store(&cap->active, false);
    return NULL;
}
