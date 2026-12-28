import { readFile } from 'node:fs/promises';
import assert from 'node:assert/strict';
import test from 'node:test';
const source = await readFile(new URL('../web/p2p/routes.js', import.meta.url), 'utf8');
const routes = await import('data:text/javascript;base64,' + Buffer.from(source).toString('base64'));
test('P2P display selection preserves the static hosting path and pinned identity', () => {
  globalThis.window = { __p2pMode: true };
  globalThis.location = new URL('https://example.org/p2pRemote/?codec=h264#host=trusted&room=example');
  const selected = routes.displayURL('screen/2');
  assert.equal(selected, '/p2pRemote/?codec=h264&display=screen%2F2#host=trusted&room=example');
  globalThis.location = new URL(selected, 'https://example.org');
  assert.equal(routes.requestedDisplay(), 'screen/2');
  assert.equal(routes.displayURL(null), '/p2pRemote/?codec=h264#host=trusted&room=example');
});
test('inherited direct viewer display paths remain compatible', () => {
  globalThis.window = { __p2pMode: false };
  globalThis.location = new URL('https://example.org/display/screen?codec=h264');
  assert.equal(routes.requestedDisplay(), 'screen');
  assert.equal(routes.displayURL('other'), '/display/other?codec=h264');
});
