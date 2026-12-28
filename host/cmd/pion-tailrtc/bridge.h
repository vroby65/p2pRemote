// SPDX-License-Identifier: AGPL-3.0
#ifndef P2PREMOTE_BRIDGE_H
#define P2PREMOTE_BRIDGE_H
#include "../../../tailrtc/include/tailrtc.h"
void p2p_cb_connected(tailrtc_config_t *c);
void p2p_cb_disconnected(tailrtc_config_t *c);
void p2p_cb_keyframe(tailrtc_config_t *c);
void p2p_cb_bitrate(tailrtc_config_t *c, uint32_t rate);
void p2p_cb_open(tailrtc_config_t *c, const char *label);
void p2p_cb_message(tailrtc_config_t *c, const uint8_t *data, size_t len);
#endif
