#!/usr/bin/env python3
"""Headless Chrome checks for the invitation-only p2pRemote viewer UI."""

from __future__ import annotations

import functools
import http.server
import json
import sys
import tempfile
import threading
import time
import urllib.parse
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tests"))

from e2e.smoke.cdp import CDPClient
from e2e.smoke.web_harness import Diagnostics, find_chrome, launch_chrome, open_cdp_target


class Handler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, _format: str, *_args: object) -> None:
        pass

    def do_GET(self) -> None:
        path = urllib.parse.urlsplit(self.path).path
        if path == "/api/status":
            self._json({})
        elif path == "/api/config":
            self._json({})
        else:
            super().do_GET()

    def _json(self, value: object) -> None:
        body = json.dumps(value).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def wait_for(cdp: CDPClient, session: str, expression: str, timeout: float = 10) -> object:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        value = cdp.evaluate(expression, session)
        if value:
            return value
        time.sleep(0.05)
    raise AssertionError(f"Timed out waiting for: {expression}")


def main() -> int:
    handler = functools.partial(Handler, directory=str(ROOT / "web"))
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    port = server.server_address[1]
    origin = f"http://127.0.0.1:{port}"

    with tempfile.TemporaryDirectory(prefix="p2p-invite-ui-") as directory:
        profile = Path(directory)
        chrome, websocket = launch_chrome(find_chrome(), profile, startup_timeout=15)
        cdp = CDPClient(websocket, timeout=15, handshake_timeout=15)
        diagnostics = Diagnostics()
        cdp.on_event(diagnostics.handle_event)
        target, session = open_cdp_target(cdp)
        try:
            cdp.call("Emulation.setDeviceMetricsOverride", {
                "width": 1200, "height": 800, "deviceScaleFactor": 1, "mobile": False,
                "screenWidth": 1920, "screenHeight": 1080,
            }, session_id=session)
            cdp.call("Page.addScriptToEvaluateOnNewDocument", {"source": """
              const nativeSetTimeout = window.setTimeout;
              window.setTimeout = (callback, delay, ...args) => {
                if (delay === 30000 && document.querySelector('#startupStatus')?.hidden === false &&
                    !window.expireViewerStartup) {
                  window.expireViewerStartup = () => callback(...args);
                }
                return nativeSetTimeout(callback, delay, ...args);
              };
            """}, session_id=session)
            cdp.call("Page.navigate", {"url": origin + "/p2p/auth.js"}, session_id=session)
            wait_for(cdp, session, "document.readyState === 'complete'")
            identity = cdp.evaluate(
                """(async () => {
                  const pair = await crypto.subtle.generateKey('Ed25519', true, ['sign', 'verify']);
                  const jwk = await crypto.subtle.exportKey('jwk', pair.privateKey);
                  const bytes = new TextEncoder().encode(JSON.stringify(jwk));
                  let raw = '';
                  for (const byte of bytes) raw += String.fromCharCode(byte);
                  return {
                    invite: btoa(raw).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, ''),
                    host: btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))))
                      .replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, ''),
                  };
                })()""",
                session,
            )
            assert identity["invite"] and identity["host"]
            params = urllib.parse.urlencode(
                {
                    "invite": identity["invite"],
                    "signal": "https://127.0.0.1:9",
                    "room": "invite-ui-test",
                    "host": identity["host"],
                }
            )
            for fragment in (params, params.replace("invite=", "missing="), "invite=bad", ""):
                url = f"{origin}/index.html?case={len(fragment)}#{fragment}"
                cdp.call("Page.navigate", {"url": url}, session_id=session)
                wait_for(cdp, session, f"location.href === {json.dumps(url)} && document.readyState === 'complete' && !!window.p2pReady")
                assert cdp.evaluate("p2pReady.then(api => Boolean(api))", session) == (fragment == params)
                if fragment == params:
                    wait_for(cdp, session, "document.querySelector('#startupStatus')?.getClientRects().length")
                    assert cdp.evaluate("document.querySelector('#startupMessage').textContent.trim()", session) == "Connecting to the host…"
                assert cdp.evaluate(
                    """(() => {
                      const screen = document.querySelector('#screen');
                      const visible = el => el.getClientRects().length && getComputedStyle(el).opacity !== '0' && getComputedStyle(el).visibility === 'visible';
                      return visible(screen) && !document.querySelector('input, form') &&
                        ![...document.body.querySelectorAll('*')].some(el =>
                          !el.closest('#stage, #startupStatus') && el.id !== 'viewer' && visible(el));
                    })()""", session
                ), "Viewer exposed additional controls"
                if fragment != params:
                    assert cdp.evaluate("document.querySelector('#startupStatus').hidden", session)
                if fragment == params:
                    wait_for(cdp, session, "Boolean(document.querySelector('#screen').onplaying)")
                    cdp.evaluate("window.expireViewerStartup()", session)
                    assert cdp.evaluate(
                        """document.querySelector('#startupProgress').hidden &&
                          !document.querySelector('#startupRetry').hidden &&
                          document.querySelector('#startupMessage').textContent.includes('try again')""", session
                    ), "A slow connection must show a retry action"

                    cdp.evaluate("document.querySelector('#screen').dispatchEvent(new Event('playing'))", session)
                    assert cdp.evaluate("document.querySelector('#startupStatus').hidden", session)
                    assert cdp.evaluate(
                        """['full', 'displayButton', 'sound'].every(id =>
                          document.getElementById(id).getClientRects().length > 0)""", session
                    ), "Desktop controls must be visible after playback starts"
                    cdp.evaluate("""(() => {
                      const canvas = document.createElement('canvas');
                      canvas.id = 'desktopTiles';
                      canvas.style.transform = 'translate(0px, 0px)';
                      document.querySelector('#screen').after(canvas);
                    })()""", session)
                    wait_for(cdp, session, "document.querySelector('#toolbar').classList.contains('collapsed')")
                    assert cdp.evaluate("document.querySelector('#revealBar').textContent.trim() === 'Controls'", session)
                    point = wait_for(cdp, session, """(() => {
                      const button = document.querySelector('#revealBar');
                      const rect = button.getBoundingClientRect();
                      const x = rect.x + rect.width / 2;
                      const y = rect.y + rect.height / 2;
                      if (+getComputedStyle(button).opacity < 0.9 || rect.height < 30 ||
                          !button.contains(document.elementFromPoint(x, y))) return false;
                      return { x, y };
                    })()""")
                    for event in ("mousePressed", "mouseReleased"):
                        cdp.call("Input.dispatchMouseEvent", {
                            "type": event, "button": "left", "clickCount": 1, **point,
                        }, session_id=session)
                    wait_for(cdp, session, "!document.querySelector('#toolbar').classList.contains('collapsed')")
            cdp.evaluate(
                """(async () => {
                  const { renderFilesPanel } = await import('./files-panel.js');
                  const content = document.createElement('div');
                  document.body.append(content);
                  const requests = [];
                  window.fetch = async path => {
                    requests.push(path);
                    return Response.json([
                      { name: 'Projects', directory: true },
                      { name: 'test.txt', directory: false },
                    ]);
                  };
                  const find = label => [...content.querySelectorAll('button')]
                    .find(button => button.textContent === label);
                  const click = label => find(label).click();
                  renderFilesPanel(content, () => {});
                  const check = (condition, message) => { if (!condition) throw new Error(message); };
                  async function waitFor(condition) {
                    for (let i = 0; i < 100; i++) {
                      if (condition()) return;
                      await new Promise(resolve => setTimeout(resolve, 10));
                    }
                    throw new Error(content.textContent);
                  }
                  check(!requests.length && !content.querySelector('.fileEntries'), 'Files fetched automatically');
                  click('Save on remote PC: Downloads');
                  await waitFor(() => find('Projects'));
                  check(!content.textContent.includes('test.txt'), 'Destination picker showed a file');
                  click('Projects');
                  await waitFor(() => find('Save in this folder'));
                  click('Save in this folder');
                  check(content.querySelector('.dropZone').dataset.path === 'Projects', 'Wrong upload path');
                  check(content.querySelector('.dropZone').dataset.dest === 'home', 'Wrong upload mode');
                  click('Download from remote PC…');
                  await waitFor(() => find('Save as…'));
                  let saved;
                  window.showSaveFilePicker = async ({ suggestedName }) => {
                    check(suggestedName === 'test.txt', 'Wrong suggested name');
                    return { createWritable: async () => new WritableStream({
                      write(bytes) { saved = new TextDecoder().decode(bytes); },
                    }) };
                  };
                  window.p2pRemote = { async fetch(path) {
                    check(path === '/api/files/download?path=test.txt', 'Wrong download path');
                    return new Response('file contents');
                  } };
                  click('Save as…');
                  await waitFor(() => content.querySelector('[role=status]').textContent === 'File saved');
                  check(saved === 'file contents', 'Download stream was not saved');
                  check(content.querySelector('[role=status]').textContent === 'File saved', 'Missing success status');
                  window.showSaveFilePicker = undefined;
                  window.p2pRemote.downloadPath = async name => { saved = name; };
                  click('Save ZIP…');
                  await waitFor(() => saved === 'Projects');
                  check(saved === 'Projects', 'Browser download fallback did not run');
                  content.remove();
                })()""",
                session,
            )
            assert not diagnostics.page_errors, diagnostics.page_errors
        finally:
            cdp.call("Target.closeTarget", {"targetId": target})
            chrome.terminate()
            try:
                chrome.wait(timeout=5)
            except Exception:
                chrome.kill()
                chrome.wait(timeout=5)
            server.shutdown()

    print("PASS: invitation UI is automatic, private, and reconnect-safe")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
