#include "tr_input.h"
#include "tr_input_x11.h"
#include "tr_proc.h"
#ifdef P2PREMOTE_HAS_X11
#include "capture/tr_capture_x11_virtual.h"
#include <X11/Xatom.h>
#include <X11/Xlib.h>
#endif

#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/eventfd.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#include <wayland-client.h>

enum {
    TR_CLIP_TIMEOUT_MS   = 1500,
    TR_CLIP_MAX_BYTES    = 16 * 1024 * 1024, /* 16 MiB cap */
    TR_CLIP_TYPES_CAP    = 8192,
};

static const char wlr_manager[] = "zwlr_data_control_manager_v1";
static const char ext_manager[] = "ext_data_control_manager_v1";

struct clipboard_globals {
    bool wlr, ext;
};

static void clipboard_global(void *data, struct wl_registry *registry, uint32_t name,
                             const char *interface, uint32_t version) {
    (void)registry; (void)name; (void)version;
    struct clipboard_globals *globals = data;
    if (!strcmp(interface, wlr_manager)) globals->wlr = true;
    if (!strcmp(interface, ext_manager)) globals->ext = true;
}

static void clipboard_global_remove(void *data, struct wl_registry *registry, uint32_t name) {
    (void)data; (void)registry; (void)name;
}

static bool paste_supports(struct clipboard_globals globals) {
    char path[PATH_MAX];
    if (!tr_proc_resolve_in_path("wl-paste", path, sizeof(path))) return false;
    int fd = open(path, O_RDONLY | O_CLOEXEC);
    if (fd < 0) return false;
    struct stat st;
    void *image = MAP_FAILED;
    if (fstat(fd, &st) == 0 && S_ISREG(st.st_mode) && st.st_size > 0)
        image = mmap(NULL, st.st_size, PROT_READ, MAP_PRIVATE, fd, 0);
    close(fd);
    if (image == MAP_FAILED) return false;
    bool match = (globals.wlr && memmem(image, st.st_size, wlr_manager, sizeof(wlr_manager)-1)) ||
                 (globals.ext && memmem(image, st.st_size, ext_manager, sizeof(ext_manager)-1));
    munmap(image, st.st_size);
    return match;
}

bool tr_clipboard_can_poll(void) {
    if (tr_input_use_x11()) return false;
    static const struct wl_registry_listener listener = {
        .global = clipboard_global, .global_remove = clipboard_global_remove,
    };
    struct wl_display *display = wl_display_connect(NULL);
    if (!display) return false;
    struct wl_registry *registry = wl_display_get_registry(display);
    struct clipboard_globals globals = {0};
    bool ok = registry && wl_registry_add_listener(registry, &listener, &globals) == 0 &&
              wl_display_roundtrip(display) >= 0;
    if (registry) wl_registry_destroy(registry);
    wl_display_disconnect(display);
    return ok && (globals.wlr || globals.ext) && paste_supports(globals);
}

static int64_t monotonic_ms(void) {
    struct timespec ts;
    if (clock_gettime(CLOCK_MONOTONIC, &ts) != 0) {
        return 0;
    }
    return (int64_t)ts.tv_sec * 1000LL + (int64_t)(ts.tv_nsec / 1000000LL);
}

static void set_nonblock(int fd) {
    int flags = fcntl(fd, F_GETFL, 0);
    if (flags >= 0) {
        (void)fcntl(fd, F_SETFL, flags | O_NONBLOCK);
    }
}

static void set_cloexec(int fd) {
    int flags = fcntl(fd, F_GETFD, 0);
    if (flags >= 0) {
        (void)fcntl(fd, F_SETFD, flags | FD_CLOEXEC);
    }
}

static void reap_child_with_timeout(pid_t pid, int timeout_ms, int *exit_code_out) {
    if (exit_code_out) {
        *exit_code_out = -1;
    }
    if (pid <= 0) {
        return;
    }

    int status = 0;
    const int64_t deadline = monotonic_ms() + timeout_ms;
    for (;;) {
        pid_t r = waitpid(pid, &status, WNOHANG);
        if (r == pid) {
            if (exit_code_out && WIFEXITED(status)) {
                *exit_code_out = WEXITSTATUS(status);
            }
            return;
        }
        if (r < 0) {
            if (errno == EINTR) {
                continue;
            }
            return;
        }
        if (monotonic_ms() >= deadline) {
            (void)kill(pid, SIGKILL);
            while (waitpid(pid, &status, 0) < 0 && errno == EINTR) {
            }
            return;
        }
        struct timespec nap = { .tv_sec = 0, .tv_nsec = 5 * 1000 * 1000 }; /* 5 ms */
        nanosleep(&nap, NULL);
    }
}

static _Thread_local const char *clipboard_display_env;
static _Thread_local const char *clipboard_authority_env;
#ifdef P2PREMOTE_HAS_X11
static _Thread_local const char *clipboard_virtual_id;
#endif

/* env runs directly, never through a shell. These arguments contain only
 * connection metadata; the actual cookie is read from its private file. */
static const char *const *routed_argv(const char *const argv[], const char **storage, size_t capacity) {
    if (!clipboard_display_env) return argv;
    size_t i = 0;
    storage[i++] = "env";
    storage[i++] = clipboard_display_env;
    storage[i++] = clipboard_authority_env;
    for (size_t j = 0; argv[j]; ++j) {
        if (i + 1 >= capacity) return NULL;
        storage[i++] = argv[j];
    }
    storage[i] = NULL;
    return storage;
}

static int run_capture_stdout(const char *const argv[], int timeout_ms, size_t max_bytes,
                              uint8_t **buf_out, size_t *len_out) {
    const char *storage[32];
    argv = routed_argv(argv, storage, 32);
    if (!argv) return -1;
    char *buf = NULL;
    size_t len = 0;
    int exit_code = -1;
    if (tr_proc_capture(argv, timeout_ms, max_bytes, false, &buf, &len, &exit_code) != 0 ||
        exit_code != 0) {
        free(buf);
        *buf_out = NULL;
        *len_out = 0;
        return -1;
    }
    *buf_out = (uint8_t *)buf;
    *len_out = len;
    return 0;
}

#ifdef P2PREMOTE_HAS_X11
#define TR_CLIP_OWNER_MAX_TARGETS 8
#define TR_CLIP_OWNER_INCR_THRESHOLD (128u * 1024u)
#define TR_CLIP_OWNER_INCR_CHUNK 65536u

typedef struct {
    Atom atom;
    Atom type;
    const uint8_t *data;
    size_t len;
} x11_clip_target_t;

typedef struct x11_clip_owner {
    Display *display;
    Window window;
    Atom clipboard;
    Atom targets_atom;
    Atom incr_atom;
    x11_clip_target_t targets[TR_CLIP_OWNER_MAX_TARGETS];
    size_t target_count;
    bool incr_active;
    Window incr_requestor;
    Atom incr_property;
    Atom incr_type;
    const uint8_t *incr_data;
    size_t incr_len;
    size_t incr_offset;
    long incr_old_mask;
    bool incr_mask_saved;
    uint8_t *owned[2];
    pthread_t thread;
    bool thread_started;
    bool detached;
    atomic_bool stop;
    atomic_bool finished;
    int wake_fd;
    char display_key[64];
    struct x11_clip_owner *next;
} x11_clip_owner_t;

static pthread_mutex_t g_x11_owners_mu = PTHREAD_MUTEX_INITIALIZER;
static x11_clip_owner_t *g_x11_owners = NULL;

static void x11_clip_owner_cleanup(x11_clip_owner_t *owner) {
    if (!owner) return;
    if (owner->display) {
        if (owner->window) XDestroyWindow(owner->display, owner->window);
        if (owner->detached) {
            XCloseDisplay(owner->display);
        } else {
            tr_x11_close_display(owner->display);
        }
        owner->display = NULL;
        owner->window = 0;
    }
    free(owner->owned[0]);
    free(owner->owned[1]);
    owner->owned[0] = NULL;
    owner->owned[1] = NULL;
    if (owner->wake_fd >= 0) {
        close(owner->wake_fd);
        owner->wake_fd = -1;
    }
}

static void x11_clip_owner_free(x11_clip_owner_t *owner) {
    if (!owner) return;
    x11_clip_owner_cleanup(owner);
    free(owner);
}

static void x11_clip_owner_stop_locked(x11_clip_owner_t *owner) {
    if (owner->thread_started) {
        if (!atomic_load(&owner->finished)) {
            atomic_store(&owner->stop, true);
            if (owner->wake_fd >= 0) {
                uint64_t one = 1;
                ssize_t ignored = write(owner->wake_fd, &one, sizeof(one));
                (void)ignored;
            }
        }
        pthread_join(owner->thread, NULL);
        owner->thread_started = false;
    }
}

static void x11_clip_reap_finished_locked(void) {
    x11_clip_owner_t **link = &g_x11_owners;
    while (*link) {
        x11_clip_owner_t *owner = *link;
        if (atomic_load(&owner->finished)) {
            *link = owner->next;
            if (owner->thread_started) {
                pthread_join(owner->thread, NULL);
                owner->thread_started = false;
            }
            x11_clip_owner_free(owner);
        } else {
            link = &owner->next;
        }
    }
}

static void x11_clip_stop_matching_locked_except(const x11_clip_owner_t *keep) {
    x11_clip_owner_t **link = &g_x11_owners;
    while (*link) {
        x11_clip_owner_t *owner = *link;
        if (owner != keep && keep &&
            strcmp(owner->display_key, keep->display_key) == 0) {
            *link = owner->next;
            x11_clip_owner_stop_locked(owner);
            x11_clip_owner_free(owner);
        } else {
            link = &owner->next;
        }
    }
}

static void x11_clip_stop_matching_locked(const char *display_key) {
    x11_clip_owner_t **link = &g_x11_owners;
    while (*link) {
        x11_clip_owner_t *owner = *link;
        if (strcmp(owner->display_key, display_key) == 0) {
            *link = owner->next;
            x11_clip_owner_stop_locked(owner);
            x11_clip_owner_free(owner);
        } else {
            link = &owner->next;
        }
    }
}

void tr_clipboard_stop_virtual_owners(const char *display_id) {
    if (!display_id || !display_id[0]) return;
    pthread_mutex_lock(&g_x11_owners_mu);
    x11_clip_stop_matching_locked(display_id);
    pthread_mutex_unlock(&g_x11_owners_mu);
}

static void x11_clip_stop_current_owners(void) {
    char key[64] = {0};
    if (clipboard_virtual_id) snprintf(key, sizeof(key), "%s", clipboard_virtual_id);
    pthread_mutex_lock(&g_x11_owners_mu);
    x11_clip_reap_finished_locked();
    x11_clip_stop_matching_locked(key);
    pthread_mutex_unlock(&g_x11_owners_mu);
}

static void x11_clip_send_notify(x11_clip_owner_t *owner,
                                 const XSelectionRequestEvent *req,
                                 Atom property) {
    XEvent ev;
    memset(&ev, 0, sizeof(ev));
    ev.xselection.type = SelectionNotify;
    ev.xselection.display = owner->display;
    ev.xselection.requestor = req->requestor;
    ev.xselection.selection = req->selection;
    ev.xselection.target = req->target;
    ev.xselection.property = property;
    ev.xselection.time = req->time;
    XSendEvent(owner->display, req->requestor, False, NoEventMask, &ev);
    XFlush(owner->display);
}

static bool x11_clip_start_incr(x11_clip_owner_t *owner,
                                const XSelectionRequestEvent *req,
                                Atom property, const x11_clip_target_t *target) {
    unsigned long lower = (unsigned long)target->len;
    XChangeProperty(owner->display, req->requestor, property, owner->incr_atom,
                    32, PropModeReplace, (const unsigned char *)&lower, 1);
    XWindowAttributes attr;
    if (XGetWindowAttributes(owner->display, req->requestor, &attr)) {
        owner->incr_old_mask = attr.your_event_mask;
        owner->incr_mask_saved = true;
        XSelectInput(owner->display, req->requestor,
                     attr.your_event_mask | PropertyChangeMask);
    }
    owner->incr_active = true;
    owner->incr_requestor = req->requestor;
    owner->incr_property = property;
    owner->incr_type = target->type;
    owner->incr_data = target->data;
    owner->incr_len = target->len;
    owner->incr_offset = 0;
    return true;
}

static void x11_clip_handle_request(x11_clip_owner_t *owner,
                                    const XSelectionRequestEvent *req) {
    Atom property = req->property != None ? req->property : req->target;
    bool ok = false;
    if (!owner->incr_active) {
        if (req->target == owner->targets_atom) {
            Atom advertised[TR_CLIP_OWNER_MAX_TARGETS + 1];
            size_t count = 0;
            advertised[count++] = owner->targets_atom;
            for (size_t i = 0; i < owner->target_count; ++i) {
                advertised[count++] = owner->targets[i].atom;
            }
            XChangeProperty(owner->display, req->requestor, property, XA_ATOM,
                            32, PropModeReplace,
                            (const unsigned char *)advertised, (int)count);
            ok = true;
        } else {
            for (size_t i = 0; i < owner->target_count; ++i) {
                const x11_clip_target_t *target = &owner->targets[i];
                if (target->atom != req->target) continue;
                if (target->len <= TR_CLIP_OWNER_INCR_THRESHOLD) {
                    XChangeProperty(owner->display, req->requestor, property,
                                    target->type, 8, PropModeReplace,
                                    target->data, (int)target->len);
                    ok = true;
                } else {
                    ok = x11_clip_start_incr(owner, req, property, target);
                }
                break;
            }
        }
    }
    x11_clip_send_notify(owner, req, ok ? property : None);
}

static void x11_clip_handle_property(x11_clip_owner_t *owner,
                                     const XPropertyEvent *event) {
    if (!owner->incr_active || event->state != PropertyDelete ||
        event->window != owner->incr_requestor ||
        event->atom != owner->incr_property) {
        return;
    }
    size_t remaining = owner->incr_len - owner->incr_offset;
    if (remaining == 0) {
        const unsigned char empty = 0;
        XChangeProperty(owner->display, owner->incr_requestor, owner->incr_property,
                        owner->incr_type, 8, PropModeReplace, &empty, 0);
        if (owner->incr_mask_saved) {
            XSelectInput(owner->display, owner->incr_requestor, owner->incr_old_mask);
        }
        owner->incr_active = false;
        owner->incr_mask_saved = false;
        XFlush(owner->display);
        return;
    }
    size_t chunk = remaining > TR_CLIP_OWNER_INCR_CHUNK
                        ? TR_CLIP_OWNER_INCR_CHUNK : remaining;
    XChangeProperty(owner->display, owner->incr_requestor, owner->incr_property,
                    owner->incr_type, 8, PropModeReplace,
                    owner->incr_data + owner->incr_offset, (int)chunk);
    owner->incr_offset += chunk;
    XFlush(owner->display);
}

static void *x11_clip_owner_thread(void *arg) {
    x11_clip_owner_t *owner = (x11_clip_owner_t *)arg;
    const int fd = ConnectionNumber(owner->display);
    while (!atomic_load(&owner->stop)) {
        while (XPending(owner->display) > 0) {
            XEvent ev;
            XNextEvent(owner->display, &ev);
            if (ev.type == SelectionRequest) {
                x11_clip_handle_request(owner, &ev.xselectionrequest);
            } else if (ev.type == SelectionClear) {
                if (ev.xselectionclear.selection == owner->clipboard) {
                    atomic_store(&owner->stop, true);
                    break;
                }
            } else if (ev.type == PropertyNotify) {
                x11_clip_handle_property(owner, &ev.xproperty);
            }
        }
        if (atomic_load(&owner->stop)) break;
        struct pollfd pfds[2] = {
            { .fd = fd, .events = POLLIN },
            { .fd = owner->wake_fd, .events = POLLIN },
        };
        int rc = poll(pfds, 2, -1);
        if (rc < 0) {
            if (errno == EINTR) continue;
            break;
        }
        if (pfds[1].revents & POLLIN) {
            uint64_t value;
            ssize_t ignored = read(owner->wake_fd, &value, sizeof(value));
            (void)ignored;
            if (atomic_load(&owner->stop)) break;
        }
        if (pfds[0].revents & (POLLERR | POLLHUP | POLLNVAL)) break;
    }
    x11_clip_owner_cleanup(owner);
    atomic_store(&owner->finished, true);
    return NULL;
}

static int x11_clip_write_html_owner(const char *html, size_t html_len,
                                     const char *fallback_text, size_t text_len) {
    if (!html || html_len == 0 || html_len > TR_CLIP_MAX_BYTES) return -1;
    bool have_text = fallback_text && text_len > 0 && text_len <= TR_CLIP_MAX_BYTES;

    x11_clip_owner_t *owner = calloc(1, sizeof(*owner));
    if (!owner) return -1;
    owner->wake_fd = -1;
    atomic_init(&owner->stop, false);
    atomic_init(&owner->finished, false);
    if (clipboard_virtual_id) {
        snprintf(owner->display_key, sizeof(owner->display_key), "%s", clipboard_virtual_id);
    }
    owner->owned[0] = (uint8_t *)malloc(html_len);
    if (have_text) owner->owned[1] = (uint8_t *)malloc(text_len);
    if (!owner->owned[0] || (have_text && !owner->owned[1])) {
        x11_clip_owner_free(owner);
        return -1;
    }
    memcpy(owner->owned[0], html, html_len);
    if (have_text) memcpy(owner->owned[1], fallback_text, text_len);

    owner->display = tr_x11_open_display(clipboard_virtual_id);
    if (!owner->display) {
        x11_clip_owner_free(owner);
        return -1;
    }
    Display *d = owner->display;
    owner->window = XCreateSimpleWindow(d, DefaultRootWindow(d), 0, 0, 1, 1, 0, 0, 0);
    if (!owner->window) {
        x11_clip_owner_free(owner);
        return -1;
    }
    owner->clipboard = XInternAtom(d, "CLIPBOARD", False);
    owner->targets_atom = XInternAtom(d, "TARGETS", False);
    owner->incr_atom = XInternAtom(d, "INCR", False);
    Atom html_atom = XInternAtom(d, "text/html", False);
    Atom plain_mime_atom = XInternAtom(d, "text/plain;charset=utf-8", False);
    Atom plain_atom = XInternAtom(d, "text/plain", False);
    Atom utf8_atom = XInternAtom(d, "UTF8_STRING", False);

    owner->targets[owner->target_count++] = (x11_clip_target_t){
        .atom = html_atom, .type = html_atom,
        .data = owner->owned[0], .len = html_len,
    };
    if (have_text) {
        owner->targets[owner->target_count++] = (x11_clip_target_t){
            .atom = plain_mime_atom, .type = plain_mime_atom,
            .data = owner->owned[1], .len = text_len,
        };
        owner->targets[owner->target_count++] = (x11_clip_target_t){
            .atom = utf8_atom, .type = utf8_atom,
            .data = owner->owned[1], .len = text_len,
        };
        owner->targets[owner->target_count++] = (x11_clip_target_t){
            .atom = plain_atom, .type = plain_atom,
            .data = owner->owned[1], .len = text_len,
        };
    }

    XSetSelectionOwner(d, owner->clipboard, owner->window, CurrentTime);
    XSync(d, False);
    if (XGetSelectionOwner(d, owner->clipboard) != owner->window) {
        x11_clip_owner_free(owner);
        return -1;
    }
    owner->wake_fd = eventfd(0, EFD_NONBLOCK | EFD_CLOEXEC);
    if (owner->wake_fd < 0) {
        XSetSelectionOwner(d, owner->clipboard, None, CurrentTime);
        XSync(d, False);
        x11_clip_owner_free(owner);
        return -1;
    }

    /* The owner owns its display connection and closes it directly so virtual
     * desktop teardown can stop the thread without a lock inversion. */
    tr_x11_detach_display(d);
    owner->detached = true;

    pthread_mutex_lock(&g_x11_owners_mu);
    x11_clip_reap_finished_locked();
    owner->next = g_x11_owners;
    g_x11_owners = owner;
    if (pthread_create(&owner->thread, NULL, x11_clip_owner_thread, owner) != 0) {
        g_x11_owners = owner->next;
        owner->next = NULL;
        pthread_mutex_unlock(&g_x11_owners_mu);
        XSetSelectionOwner(d, owner->clipboard, None, CurrentTime);
        XSync(d, False);
        x11_clip_owner_free(owner);
        return -1;
    }
    owner->thread_started = true;
    /* Replacing a rich selection stops the previous owner thread for this display. */
    x11_clip_stop_matching_locked_except(owner);
    pthread_mutex_unlock(&g_x11_owners_mu);
    return 0;
}
#endif

static bool mime_list_contains(const char *list, const char *target) {
    if (!list || !target) {
        return false;
    }
    const size_t tlen = strlen(target);
    const char *p = list;
    while (*p) {
        const char *nl = strchr(p, '\n');
        size_t line_len = nl ? (size_t)(nl - p) : strlen(p);
        while (line_len > 0 && (p[line_len - 1] == '\r' || p[line_len - 1] == ' ')) {
            --line_len;
        }
        if (line_len == tlen && strncmp(p, target, tlen) == 0) {
            return true;
        }
        if (!nl) {
            break;
        }
        p = nl + 1;
    }
    return false;
}

int tr_clipboard_read(char *mime_out, size_t mime_cap, uint8_t **data_out, size_t *len_out) {
    if (!data_out || !len_out) {
        return -1;
    }
    *data_out = NULL;
    *len_out = 0;

    /* Probe advertised MIME types first */
    const bool x11 = tr_input_use_x11();
    const char *list_wl[] = { "wl-paste", "--list-types", NULL };
    const char *list_x11[] = { "xclip", "-selection", "clipboard", "-out", "-target", "TARGETS", NULL };
    const char *const *list_argv = x11 ? list_x11 : list_wl;
    uint8_t *types_buf = NULL;
    size_t types_len = 0;
    const char *chosen_mime = NULL;

    if (run_capture_stdout(list_argv, 1000, TR_CLIP_TYPES_CAP, &types_buf, &types_len) == 0 &&
        types_buf != NULL) {
        const char *types_str = (const char *)types_buf;
        if (mime_list_contains(types_str, "x-kde-passwordManagerHint")) {
            free(types_buf);
            return -1;
        }
        /* Respect caller's pre-filled MIME hint if available */
        if (mime_out && mime_cap > 0 && mime_out[0] != '\0' &&
            mime_list_contains(types_str, mime_out)) {
            chosen_mime = mime_out;
        } else if (mime_list_contains(types_str, "text/plain;charset=utf-8")) {
            chosen_mime = "text/plain;charset=utf-8";
        } else if (mime_list_contains(types_str, "text/plain")) {
            chosen_mime = "text/plain";
        } else if (mime_list_contains(types_str, "UTF8_STRING")) {
            chosen_mime = "UTF8_STRING";
        } else if (mime_list_contains(types_str, "image/png")) {
            chosen_mime = "image/png";
        }
    }

    char mime_copy[128] = { 0 };
    if (chosen_mime) {
        snprintf(mime_copy, sizeof(mime_copy), "%s", chosen_mime);
    }
    free(types_buf);

    if (mime_copy[0] == '\0') {
        /* Fallback to the conventional text atom when probing failed. */
        snprintf(mime_copy, sizeof(mime_copy), "%s", x11 ? "UTF8_STRING" : "text/plain;charset=utf-8");
    }

    const bool is_text = (strncmp(mime_copy, "text/", 5) == 0) ||
                         (strcmp(mime_copy, "UTF8_STRING") == 0);
    int rc = -1;
    if (x11) {
        const bool plain_text = strcmp(mime_copy, "text/plain;charset=utf-8") == 0 ||
                                strcmp(mime_copy, "text/plain") == 0 ||
                                strcmp(mime_copy, "UTF8_STRING") == 0;
        const char *argv[] = { "xclip", "-selection", "clipboard", "-out", "-target", mime_copy, NULL };
        rc = run_capture_stdout(argv, TR_CLIP_TIMEOUT_MS, TR_CLIP_MAX_BYTES, data_out, len_out);
        if (rc == 0 && plain_text) {
            snprintf(mime_copy, sizeof(mime_copy), "%s", "text/plain;charset=utf-8");
        }
    } else if (is_text) {
        const char *argv[] = { "wl-paste", "--no-newline", "--type", mime_copy, NULL };
        rc = run_capture_stdout(argv, TR_CLIP_TIMEOUT_MS, TR_CLIP_MAX_BYTES, data_out, len_out);
        if (rc != 0) {
            const char *fallback_argv[] = { "wl-paste", "--no-newline", NULL };
            rc = run_capture_stdout(fallback_argv, TR_CLIP_TIMEOUT_MS, TR_CLIP_MAX_BYTES,
                                    data_out, len_out);
            if (rc == 0) {
                snprintf(mime_copy, sizeof(mime_copy), "%s", "text/plain;charset=utf-8");
            }
        }
    } else {
        const char *argv[] = { "wl-paste", "--type", mime_copy, NULL };
        rc = run_capture_stdout(argv, TR_CLIP_TIMEOUT_MS, TR_CLIP_MAX_BYTES, data_out, len_out);
    }

    if (rc == 0 && mime_out && mime_cap > 0) {
        if (strcmp(mime_copy, "UTF8_STRING") == 0 || strcmp(mime_copy, "text/plain") == 0) {
            snprintf(mime_out, mime_cap, "%s", "text/plain;charset=utf-8");
        } else {
            snprintf(mime_out, mime_cap, "%s", mime_copy);
        }
    }
    return rc;
}

int tr_clipboard_write(const char *mime, const uint8_t *data, size_t len) {
    if (!data && len > 0) {
        return -1;
    }
    if (len > TR_CLIP_MAX_BYTES) {
        return -1;
    }
#ifdef P2PREMOTE_HAS_X11
    if (tr_input_use_x11()) x11_clip_stop_current_owners();
#endif

    char mime_buf[128];
    if (mime && mime[0] != '\0') {
        snprintf(mime_buf, sizeof(mime_buf), "%s", mime);
    } else {
        snprintf(mime_buf, sizeof(mime_buf), "%s", "text/plain;charset=utf-8");
    }

    const bool x11 = tr_input_use_x11();
    const bool plain_text = strcmp(mime_buf, "text/plain;charset=utf-8") == 0 ||
                            strcmp(mime_buf, "text/plain") == 0;
    const char *target = x11 && plain_text ? "UTF8_STRING" : mime_buf;

    int pipefd[2];
    if (pipe(pipefd) != 0) {
        return -1;
    }
    set_cloexec(pipefd[0]);
    set_cloexec(pipefd[1]);

    pid_t pid = fork();
    if (pid < 0) {
        close(pipefd[0]);
        close(pipefd[1]);
        return -1;
    }

    if (pid == 0) {
        /* Child process: redirect stdout/stderr to /dev/null and stdin to pipe */
        int devnull = open("/dev/null", O_RDWR);
        if (devnull >= 0) {
            (void)dup2(devnull, STDOUT_FILENO);
            (void)dup2(devnull, STDERR_FILENO);
            if (devnull > 2) {
                close(devnull);
            }
        }
        (void)dup2(pipefd[0], STDIN_FILENO);
        close(pipefd[0]);
        close(pipefd[1]);
        tr_proc_close_fds_from(3);

        char *wl_argv[] = { "wl-copy", "--type", mime_buf, NULL };
        char *x11_argv[] = { "xclip", "-selection", "clipboard", "-in", "-target", (char *)target, NULL };
        const char *storage[32];
        const char *const *argv = routed_argv((const char *const *)(x11 ? x11_argv : wl_argv), storage, 32);
        if (argv) execvp(argv[0], (char *const *)argv);
        _exit(127);
    }

    /* Parent */
    close(pipefd[0]);
    set_nonblock(pipefd[1]);

    /* Block SIGPIPE on this thread while writing to the pipe */
    sigset_t sigpipe_set;
    sigset_t old_mask;
    sigemptyset(&sigpipe_set);
    sigaddset(&sigpipe_set, SIGPIPE);
    const bool masked = (pthread_sigmask(SIG_BLOCK, &sigpipe_set, &old_mask) == 0);

    const int64_t deadline = monotonic_ms() + TR_CLIP_TIMEOUT_MS;
    size_t written = 0;
    bool write_ok = true;

    while (written < len) {
        int64_t rem = deadline - monotonic_ms();
        if (rem <= 0) {
            write_ok = false;
            break;
        }
        struct pollfd pfd = { .fd = pipefd[1], .events = POLLOUT, .revents = 0 };
        int pr = poll(&pfd, 1, (int)rem);
        if (pr < 0) {
            if (errno == EINTR) {
                continue;
            }
            write_ok = false;
            break;
        }
        if (pr == 0) {
            write_ok = false;
            break;
        }
        if (pfd.revents & POLLOUT) {
            ssize_t n = write(pipefd[1], data + written, len - written);
            if (n > 0) {
                written += (size_t)n;
            } else if (n < 0 && errno != EAGAIN && errno != EWOULDBLOCK && errno != EINTR) {
                write_ok = false;
                break;
            }
        } else if (pfd.revents & (POLLERR | POLLHUP | POLLNVAL)) {
            write_ok = false;
            break;
        }
    }

    close(pipefd[1]);

    if (masked) {
#ifdef __linux__
        /* Drain any pending SIGPIPE generated by this thread before restoring mask */
        struct timespec zero = { 0, 0 };
        while (sigtimedwait(&sigpipe_set, NULL, &zero) > 0) {
        }
#endif
        (void)pthread_sigmask(SIG_SETMASK, &old_mask, NULL);
    }

    if (!write_ok) {
        (void)kill(pid, SIGKILL);
        reap_child_with_timeout(pid, 200, NULL);
        return -1;
    }

    int exit_code = -1;
    int64_t rem = deadline - monotonic_ms();
    reap_child_with_timeout(pid, rem > 100 ? (int)rem : 100, &exit_code);
    return (exit_code == 0) ? 0 : -1;
}

int tr_clipboard_write_html(const char *html, size_t html_len,
                            const char *fallback_text, size_t text_len) {
    if (!html) return -1;
#ifdef P2PREMOTE_HAS_X11
    if (tr_input_use_x11()) {
        int rc = x11_clip_write_html_owner(html, html_len, fallback_text, text_len);
        if (rc == 0) return 0;
        if (fallback_text && text_len > 0) {
            return tr_clipboard_write("text/plain;charset=utf-8",
                                      (const uint8_t *)fallback_text, text_len);
        }
        return -1;
    }
#endif
    if (tr_clipboard_write("text/html", (const uint8_t *)html, html_len) == 0) {
        return 0;
    }
    if (fallback_text && text_len > 0) {
        return tr_clipboard_write("text/plain;charset=utf-8",
                                  (const uint8_t *)fallback_text, text_len);
    }
    return -1;
}

#ifdef P2PREMOTE_HAS_X11
/* The pin is held until all subprocess I/O finishes, so deletion or resize
 * cannot remove the server or its Xauthority midway through an operation. */
static Display *clipboard_scope_begin(const char *id, char *display, size_t display_cap,
                                      char *authority, size_t authority_cap) {
    Display *connection = tr_x11_open_display(id);
    char name[32], file[160];
    if (!connection) return NULL;
    if (tr_x11_display_environment(connection, name, sizeof(name), file, sizeof(file)) != 0) {
        tr_x11_close_display(connection);
        return NULL;
    }
    snprintf(display, display_cap, "DISPLAY=%s", name);
    snprintf(authority, authority_cap, "XAUTHORITY=%s", file);
    return connection;
}
#endif

int tr_clipboard_read_for_display(const char *id, char *mime, size_t mime_cap,
                                  uint8_t **data, size_t *length) {
#ifdef P2PREMOTE_HAS_X11
    if (!tr_input_use_x11() || !tr_x11_virtual_id(id))
        return tr_clipboard_read(mime, mime_cap, data, length);
    if (data) *data = NULL;
    if (length) *length = 0;
    char display[64], authority[192];
    Display *pin = clipboard_scope_begin(id, display, sizeof(display), authority, sizeof(authority));
    if (!pin) return -1;
    const char *previous_display = clipboard_display_env, *previous_authority = clipboard_authority_env;
    clipboard_display_env = display;
    clipboard_authority_env = authority;
    int rc = tr_clipboard_read(mime, mime_cap, data, length);
    clipboard_display_env = previous_display;
    clipboard_authority_env = previous_authority;
    tr_x11_close_display(pin);
    return rc;
#else
    (void)id;
    return tr_clipboard_read(mime, mime_cap, data, length);
#endif
}

int tr_clipboard_write_for_display(const char *id, const char *mime, const uint8_t *data, size_t length) {
#ifdef P2PREMOTE_HAS_X11
    if (!tr_input_use_x11() || !tr_x11_virtual_id(id))
        return tr_clipboard_write(mime, data, length);
    char display[64], authority[192];
    Display *pin = clipboard_scope_begin(id, display, sizeof(display), authority, sizeof(authority));
    if (!pin) return -1;
    const char *previous_display = clipboard_display_env, *previous_authority = clipboard_authority_env;
    clipboard_display_env = display;
    clipboard_authority_env = authority;
    int rc = tr_clipboard_write(mime, data, length);
    clipboard_display_env = previous_display;
    clipboard_authority_env = previous_authority;
    tr_x11_close_display(pin);
    return rc;
#else
    (void)id;
    return tr_clipboard_write(mime, data, length);
#endif
}

int tr_clipboard_write_html_for_display(const char *id, const char *html, size_t html_len,
                                        const char *fallback_text, size_t text_len) {
#ifdef P2PREMOTE_HAS_X11
    if (!tr_input_use_x11() || !tr_x11_virtual_id(id))
        return tr_clipboard_write_html(html, html_len, fallback_text, text_len);
    char display[64], authority[192];
    Display *pin = clipboard_scope_begin(id, display, sizeof(display), authority, sizeof(authority));
    if (!pin) return -1;
    const char *previous_display = clipboard_display_env;
    const char *previous_authority = clipboard_authority_env;
    const char *previous_virtual = clipboard_virtual_id;
    clipboard_display_env = display;
    clipboard_authority_env = authority;
    clipboard_virtual_id = id;
    int rc = tr_clipboard_write_html(html, html_len, fallback_text, text_len);
    clipboard_display_env = previous_display;
    clipboard_authority_env = previous_authority;
    clipboard_virtual_id = previous_virtual;
    tr_x11_close_display(pin);
    return rc;
#else
    (void)id;
    return tr_clipboard_write_html(html, html_len, fallback_text, text_len);
#endif
}
