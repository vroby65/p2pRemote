const EN_DICT = {
  "stage.aria": "Remote desktop",
  "hud.connecting": "Connecting…",
  "hud.waiting": "Waiting…",
  "hud.loss": "{pct}% loss",
  "net.slowHint": "Slow connection",
  "net.slowHintCheckRelay": "Slow connection · Check relay in Stream",
  "net.switchedH264": "Switched to H.264 for smoother playback.",
  "toast.dismiss": "Dismiss",
  "drop.downloads.title": "Downloads",
  "drop.desktop.title": "Desktop",
  "drop.clipboard.title": "Clipboard",
  "drop.default": "Default",
  "drop.copyToDesktop": "Copy to Desktop",
  "drop.copyToFolder": "Copy to {name}",
  "drop.copyToDownloads": "Copy to Downloads",
  "drop.pasteInto": "Drop to paste into {name}",
  "mouse.controls": "Mouse controls",
  "mouse.left.aria": "Left click or hold to drag",
  "mouse.mid.aria": "Middle click or hold to drag",
  "mouse.right.aria": "Right click or hold to drag",
  "keys.special": "Special keys",
  "keys.hide": "Hide keyboard",
  "conn.connecting": "Connecting to your desktop…",
  "conn.connectingTo": "Connecting to {name}…",
  "conn.connect": "Connect",
  "conn.badToken": "Incorrect passcode.",
  "conn.switchDirection": "Disconnect and switch",
  "conn.cancel": "Cancel",
  "conn.reconnect": "Reconnect",
  "conn.failed": "Couldn’t connect to the remote desktop.",
  "ai.copy": "Copy for AI",
  "ai.copied": "Copied · Paste to AI",
  "conn.enableDataSaver": "Enable Data Saver",
  "conn.tryH264": "Switch to H.264",
  "conn.diagIce": "Connecting to host…",
  "conn.diagNoVideo": "Connected · waiting for video…",
  "conn.diagDecode": "Connected · starting video…",
  "conn.addVirtual": "Add virtual display",
  "conn.sameDevice": "This is your own desktop. Choose another desktop from the p2pRemote menu.",
  "conn.displayGone": "This display is no longer connected.",
  "conn.needScreenPerm": "Enable Screen Recording on the host to view its desktop.",
  "conn.noDisplay": "No display connected on this device.",
  "conn.desktopUnavailable": "Sign in to your Linux desktop to start streaming.",
  "conn.desktopRoot": "Sign in to your Linux desktop and run p2pRemote as your regular user instead of root.",
  "conn.activeOtherTab": "This display is active in another tab.",
  "conn.noWebRTC": "This browser cannot show the remote desktop. Try another browser.",
  "conn.directionSwitched": "Control switched to the other desktop.",
  "conn.lost": "Connection lost.",
  "conn.sessionLocked": "The host is locked. Unlock it on the host, then reconnect.",
  "conn.reverseControl": "{name} is controlling this device. Switching will disconnect its remote desktop sessions with this device.",
  "conn.kept": "Existing connection kept.",
  "toolbar.aria": "Desktop controls",
  "toolbar.pin": "Pin toolbar",
  "toolbar.pinTitle": "Pin toolbar (keep visible)",
  "toolbar.unpinTitle": "Unpin toolbar (auto-hide)",
  "toolbar.display": "Display",
  "toolbar.displayTitle": "Display & resolution",
  "toolbar.stream": "Stream",
  "toolbar.streamTitle": "Stream & connection",
  "toolbar.sound": "Sound",
  "toolbar.mute": "Mute remote sound",
  "toolbar.unmute": "Unmute remote sound",
  "toolbar.mouse": "Mouse",
  "toolbar.mouseAria": "Toggle mouse buttons",
  "toolbar.keys": "Keys",
  "toolbar.fullscreen": "Full screen",
  "toolbar.exitFullscreen": "Exit full screen",
  "toolbar.fullscreenAria": "Toggle full screen",
  "toolbar.showControls": "Show controls",
  "toolbar.remoteInput": "Remote text input",
  "panel.displays": "Displays",
  "panel.scale": "Scale",
  "panel.fit": "Fit",
  "panel.actual": "1:1",
  "panel.openNewTab": "Open in new tab",
  "panel.openNamedNewTab": "Open {name} in new tab",
  "panel.removeVirtual": "Remove virtual display",
  "panel.addVirtualRow": "+ Add virtual display",
  "panel.addingVirtualDriver": "Setting up virtual display… approve any Windows driver prompt if shown",
  "panel.addVirtualTitle": "Create a virtual display matched 1:1 to this screen",
  "panel.streamMode": "Mode",
  "panel.auto": "Maxxing",
  "panel.dataSaver": "Data Saver",
  "panel.streamModeDesc": "Sharp image with best smoothness when possible. Data Saver uses less bandwidth.",
  "panel.statsHud": "Stats HUD",
  "panel.off": "Off",
  "panel.on": "On",
  "panel.sendCad": "Send Ctrl+Alt+Del",
  "sas.requiresUnlock": "Enable Remote Unlock in the Windows p2pRemote app to send Ctrl+Alt+Del.",
  "panel.advanced": "Advanced & diagnostics",
  "panel.swapCtrlCmd": "Swap Ctrl / Cmd",
  "panel.relayFixAction": "Copy AI fix prompt",
  "panel.relayFixCopied": "Copied",
  "panel.relayFixPrompt": "Read https://github.com/vroby65/p2pRemote and diagnose why p2pRemote on {host} is relayed via {path}{detail}, then help me switch to a direct P2P connection.",
  "mode.retina": "Retina",
  "mode.retinaAria": "Retina scaling",
  "mode.retinaNote": "macOS uses 1× or 2× scaling.",
  "mode.match": "Match my screen",
  "mode.matchSize": "Match my screen ({size})",
  "mode.matchedSize": "Matched ({size})",
  "mode.matchVirtualTitle": "Apply this resolution to the virtual display",
  "mode.matchPhysicalTitle": "Change the resolution on the host Mac’s monitor",
  "mode.restore": "Restore",
  "mode.useVirtual": "Use a virtual display",
  "mode.noPhysicalMonitor": "No physical monitor detected. Add a virtual display to match this screen.",
  "mode.hostResolution": "Host resolution",
  "transfer.uploadFailed": "Upload failed.",
  "transfer.networkError": "Network error during upload.",
  "transfer.copiedOn": "Copied on {name}",
  "transfer.copy": "Copy",
  "transfer.pasteTo": "Paste to {name}",
  "transfer.paste": "Paste",
  "transfer.downloadLabel": "Download \"{name}\" ({size})",
  "transfer.download": "Download",
  "transfer.fileCount": "{count} files",
  "transfer.queueAria": "File transfers",
  "transfer.queueTitle": "Transfers ({active} active)",
  "transfer.queueDone": "Transfers",
  "transfer.collapse": "Collapse",
  "transfer.expand": "Expand",
  "transfer.cancel": "Cancel",
  "transfer.cancelled": "Cancelled",
  "transfer.emptyFolder": "No files found in dropped folder.",
  "transfer.savedToDownloads": "Saved to Downloads",
  "transfer.savedToDesktop": "Saved to Desktop",
  "transfer.copiedToClipboard": "Copied to remote clipboard",
  "transfer.toastSavedDownloads": "Saved to Downloads · {summary}",
  "transfer.toastSavedDesktop": "Saved to Desktop · {summary}",
  "transfer.toastCopiedClipboard": "Copied to remote clipboard · {summary}",
  "transfer.savedToFolder": "Saved to {name}",
  "transfer.toastSavedFolder": "Saved to {name} · {summary}",
  "transfer.toastPastedInto": "Pasted into {name} · {summary}",
  "transfer.toastPasteManual": "Copied to remote clipboard — press {shortcut}",
  "transfer.etaSeconds": "{s}s left",
  "transfer.etaMinutes": "{m}m {s}s left",
  "transfer.folderProgress": "{name}/ ({done}/{total} files)",
  "transfer.multiProgress": "{count} items ({done}/{total} files)",
  "update.buttonAria": "Update host",
  "update.buttonTitle": "Update host to v{version}",
  "update.panelTitle": "New Version",
  "update.action": "Update Host",
  "update.downloading": "Downloading v{version}… {pct}%",
  "update.verifying": "Verifying update…",
  "update.installing": "Installing & restarting…",
  "update.reconnectingTitle": "Updating host to v{version}…",
  "update.reconnectingSub": "Reconnecting automatically once the host restarts.",
  "update.completedToast": "Host updated to v{version}",
  "update.failed": "Host update failed.",
};

export function t(key, vars) {
  let text = (Object.prototype.hasOwnProperty.call(EN_DICT, key) ? EN_DICT[key] : key);
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      text = text.replaceAll('{' + k + '}', String(v));
    }
  }
  return text;
}

const appliedText = new WeakMap();
const appliedTitle = new WeakMap();
const appliedPlaceholder = new WeakMap();
const appliedAria = new WeakMap();

export function applyDomI18n(root = document) {
  for (const el of root.querySelectorAll('[data-i18n]')) {
    if (appliedText.has(el) && el.textContent !== appliedText.get(el)) continue;
    const next = t(el.dataset.i18n);
    el.textContent = next;
    appliedText.set(el, next);
  }
  for (const el of root.querySelectorAll('[data-i18n-title]')) {
    if (appliedTitle.has(el) && el.title !== appliedTitle.get(el)) continue;
    const next = t(el.dataset.i18nTitle);
    el.title = next;
    appliedTitle.set(el, next);
  }
  for (const el of root.querySelectorAll('[data-i18n-placeholder]')) {
    if (appliedPlaceholder.has(el) && el.placeholder !== appliedPlaceholder.get(el)) continue;
    const next = t(el.dataset.i18nPlaceholder);
    el.placeholder = next;
    appliedPlaceholder.set(el, next);
  }
  for (const el of root.querySelectorAll('[data-i18n-aria]')) {
    const cur = typeof el.getAttribute === 'function' ? el.getAttribute('aria-label') : undefined;
    if (appliedAria.has(el) && cur !== undefined && cur !== appliedAria.get(el)) continue;
    const next = t(el.dataset.i18nAria);
    el.setAttribute('aria-label', next);
    appliedAria.set(el, next);
  }
}

export function localizeError(raw, code, status) {
  if (code === 'no-physical-monitor') return t('mode.noPhysicalMonitor');
  if (code === 'vdd-not-installed') {
    return "Virtual display isn't installed yet. Add it in p2pRemote on Windows.";
  }
  if (code === 'reverse-control') {
    return 'Another device is already controlling this host.';
  }
  if (code === 'session-locked') {
    return t('conn.sessionLocked');
  }
  const msg = typeof raw === 'string' ? raw.trim() : '';
  if (/^could not identify physical monitor\.?$/i.test(msg)) {
    return t('mode.noPhysicalMonitor');
  }
  if (!msg) return status ? 'Request failed. Please try again.' : 'File upload failed.';
  if (/\bsha-?256\b/i.test(msg) || /\b[0-9a-f]{64}\b/i.test(msg)) {
    return 'Could not verify the downloaded file. Please try again.';
  }
  if (
    /\bhttp(?:\s+status(?:\s+code)?)?\s+\d{3}\b/i.test(msg) ||
    /\bstatus(?:\s+code)?\s*[:=]?\s*\d{3}\b/i.test(msg)
  ) {
    return 'The host could not complete the request. Please try again.';
  }
  const cleaned = msg
    .replace(/\s*\(\s*(?:-?\d+|0x[0-9a-f]+)\s*\)/gi, '')
    .replace(/\s+\./g, '.')
    .trim();
  if (
    !cleaned ||
    /\b(?:coregraphics|cgerror|kcgerror|osstatus|hresult|nserror|nscocoaerrordomain|errno|webrtc|ice|sdp|hevc|h26[45]|decoder|decode|gpu|domexception|typeerror|invalidstateerror|operationerror|notallowederror|networkerror)\b/i.test(cleaned) ||
    /\b0x[0-9a-f]{4,}\b/i.test(cleaned)
  ) {
    return 'The host could not complete the request. Please try again.';
  }
  return cleaned;
}

export function localizeUnexpectedResponse() {
  return 'Host returned an unexpected response.';
}
