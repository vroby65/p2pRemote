// SPDX-License-Identifier: AGPL-3.0
import test from 'node:test';
import assert from 'node:assert/strict';
import { gatherIce } from '../web/p2p/ice.js';

function gathering(t) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  return Object.assign(new EventTarget(), {
    iceGatheringState: 'gathering',
    localDescription: { sdp: 'v=0\r\n' },
  });
}

test('one stalled interface does not discard working ICE candidates', async t => {
  const pc = gathering(t);
  const ready = gatherIce(pc);
  pc.localDescription.sdp += 'a=candidate:1 1 udp 100 192.0.2.1 5000 typ host\r\n';
  t.mock.timers.tick(4000);
  await ready;
});

test('finishing ICE early releases the offer immediately', async t => {
  const pc = gathering(t);
  const ready = gatherIce(pc);
  pc.iceGatheringState = 'complete';
  pc.dispatchEvent(new Event('icegatheringstatechange'));
  await ready;
});

test('no candidates at the short deadline keeps gathering until completion', async t => {
  const pc = gathering(t);
  let done = false;
  const ready = gatherIce(pc).then(() => { done = true; });
  t.mock.timers.tick(4000);
  await Promise.resolve();
  assert.equal(done, false);
  pc.iceGatheringState = 'complete';
  pc.dispatchEvent(new Event('icegatheringstatechange'));
  await ready;
});

test('a stalled empty offer times out so the viewer can retry', async t => {
  const pc = gathering(t);
  const ready = gatherIce(pc);
  t.mock.timers.tick(20000);
  await assert.rejects(ready, /ICE timeout/);
});
