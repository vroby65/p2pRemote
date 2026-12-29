import test from 'node:test';
import assert from 'node:assert/strict';
import { paintTiles } from '../web/desktop-tiles.js';

test('a moving tile reveals the video while the neighboring tile stays sharp', () => {
  const calls = [];
  const canvas = { width: 129, height: 1 };
  const context = {
    createImageData: (w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }),
    putImageData: (image, x, y) => calls.push(['paint', x, y, ...image.data]),
    clearRect: (...rect) => calls.push(['clear', ...rect]),
  };
  const bytes = new Uint8Array(27);
  const view = new DataView(bytes.buffer);
  [129, 1, 21, 2, 0x80000000, 1].forEach((value, i) => view.setUint32(i * 4, value, true));
  bytes.set([21, 131, 244], 24);
  assert.equal(paintTiles(canvas, context, bytes), 21);
  assert.deepEqual(calls, [
    ['clear', 0, 0, 128, 1],
    ['paint', 128, 0, 21, 131, 244, 255],
  ]);
});
