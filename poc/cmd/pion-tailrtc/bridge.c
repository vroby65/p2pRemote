// SPDX-License-Identifier: AGPL-3.0
#include "bridge.h"
#include "_cgo_export.h"
#include <stdlib.h>
#include <string.h>
struct tailrtc_s { uintptr_t handle; tailrtc_config_t config; };
tailrtc_t *tailrtc_create(const tailrtc_config_t *config) {
    if (!config) return NULL;
    tailrtc_t *s = calloc(1, sizeof(*s));
    if (!s) return NULL;
    s->config = *config;
    s->handle = p2p_create((void *)&s->config);
    if (!s->handle) { free(s); return NULL; }
    return s;
}
void tailrtc_destroy(tailrtc_t *s) { if (s) { p2p_destroy(s->handle); free(s); } }
void tailrtc_set_preferred_codec(tailrtc_t *s, const char *codec) { if (s) p2p_codec(s->handle, (char *)codec); }
/* Main10 is negotiated from the authenticated browser's SDP, not forced locally. */
void tailrtc_set_prefer_h265_main10(tailrtc_t *s, int enabled) { (void)s; (void)enabled; }
/* Pion's authorization boundary replaces the original Tailscale address filter. */
void tailrtc_set_tailscale_only(tailrtc_t *s, int enabled) { (void)s; (void)enabled; }
void tailrtc_set_bitrate_limits(tailrtc_t *s, uint32_t min_bps, uint32_t max_bps) { if (s) p2p_bitrate(s->handle,min_bps,max_bps); }
int tailrtc_handle_offer(tailrtc_t *s, const char *offer, const char *const *ips, size_t count, char *answer, size_t cap) {
    (void)ips; (void)count;
    return s ? p2p_offer(s->handle,(char *)offer,answer,cap) : -1;
}
int tailrtc_renegotiate_offer(tailrtc_t *s, const char *offer, const char *const *ips, size_t count, char *answer, size_t cap) { return tailrtc_handle_offer(s,offer,ips,count,answer,cap); }
int tailrtc_send_datachannel(tailrtc_t *s, const char *data, size_t len) { return s ? p2p_data(s->handle,(void *)data,len,0) : -1; }
int tailrtc_send_datachannel_binary(tailrtc_t *s, const uint8_t *data, size_t len) { return s ? p2p_data(s->handle,(void *)data,len,1) : -1; }
void tailrtc_set_media_clock(tailrtc_t *s, uint64_t ns) { (void)s; (void)ns; }
int tailrtc_send_audio_packet(tailrtc_t *s, const uint8_t *data, size_t len, uint32_t timestamp) { return s ? p2p_audio(s->handle,(void *)data,len,timestamp) : -1; }
int tailrtc_send_video_frame_ex(tailrtc_t *s, const tailrtc_video_frame_t *frame) { return s && frame ? p2p_video(s->handle,(void *)frame) : -1; }
void tailrtc_get_stats(tailrtc_t *s, tailrtc_stats_t *out) { if (out) { memset(out,0,sizeof(*out)); if (s) p2p_stats(s->handle,(void *)out); } }
uint16_t tailrtc_local_port(const tailrtc_t *s) { (void)s; return 0; }
void p2p_cb_connected(tailrtc_config_t *c) { if (c->on_connected) c->on_connected(c->user_data); }
void p2p_cb_disconnected(tailrtc_config_t *c) { if (c->on_disconnected) c->on_disconnected(c->user_data); }
void p2p_cb_keyframe(tailrtc_config_t *c) { if (c->on_request_keyframe) c->on_request_keyframe(c->user_data); }
void p2p_cb_bitrate(tailrtc_config_t *c, uint32_t rate) { if (c->on_target_bitrate) c->on_target_bitrate(c->user_data,rate); }
void p2p_cb_open(tailrtc_config_t *c, const char *label) { if (c->on_datachannel_open) c->on_datachannel_open(c->user_data,label); }
void p2p_cb_message(tailrtc_config_t *c, const uint8_t *data, size_t len) { if (c->on_datachannel_message) c->on_datachannel_message(c->user_data,data,len); }
