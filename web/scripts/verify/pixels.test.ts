import assert from 'node:assert/strict';
import { test } from 'node:test';
import { PNG } from 'pngjs';
import { beforeAfter, diffPixels } from './pixels.ts';

test('detects visual glyph changes when geometry stays identical and ignores identical frames', () => {
  const base = new PNG({ width: 32, height: 32 });
  base.data.fill(255);
  const baseBuf = PNG.sync.write(base);

  const head = PNG.sync.read(baseBuf);
  for (let y = 8; y < 24; y += 1) {
    for (let x = 8; x < 24; x += 1) {
      const offset = (y * 32 + x) * 4;
      head.data[offset] = 0;
      head.data[offset + 1] = 0;
      head.data[offset + 2] = 0;
    }
  }
  const headBuf = PNG.sync.write(head);

  const changed = diffPixels(baseBuf, headBuf);
  assert.ok(changed.changed >= 200);
  assert.ok(changed.regions.some((r) => r.x <= 8 && r.y <= 8 && r.x + r.w >= 24 && r.y + r.h >= 24));
  assert.equal(diffPixels(baseBuf, baseBuf).changed, 0);
});

test('pads mismatched screenshot dimensions and creates enlarged before/after crops', () => {
  const base = new PNG({ width: 64, height: 64 });
  base.data.fill(20);
  for (let i = 3; i < base.data.length; i += 4) base.data[i] = 255;

  const head = new PNG({ width: 64, height: 80 });
  head.data.fill(20);
  for (let i = 3; i < head.data.length; i += 4) head.data[i] = 255;
  for (let y = 64; y < 80; y += 1) {
    for (let x = 0; x < 64; x += 1) {
      const offset = (y * 64 + x) * 4;
      head.data[offset] = 220;
    }
  }

  const baseBuf = PNG.sync.write(base);
  const headBuf = PNG.sync.write(head);
  const diff = diffPixels(baseBuf, headBuf);
  assert.ok(diff.changed > 0);
  assert.equal(diff.diff.height, 80);

  const cropBuf = beforeAfter(baseBuf, headBuf, { x: 8, y: 8, w: 32, h: 32 }, { x: 8, y: 8, w: 32, h: 32 });
  const cropPng = PNG.sync.read(cropBuf);
  assert.ok(cropPng.width > 100);
  assert.ok(cropPng.height > 100);
});

test('ignores isolated subpixel corner jitter (<4 px) while detecting small real visual changes', () => {
  const base = new PNG({ width: 32, height: 32 });
  base.data.fill(255);
  const baseBuf = PNG.sync.write(base);

  // Single-pixel AA jitter should not produce a noisy region
  const jitter = PNG.sync.read(baseBuf);
  const jitterOffset = (10 * 32 + 10) * 4;
  jitter.data[jitterOffset] = 0;
  jitter.data[jitterOffset + 1] = 0;
  jitter.data[jitterOffset + 2] = 0;
  assert.equal(diffPixels(baseBuf, PNG.sync.write(jitter)).regions.length, 0);

  // Real 3x3 (9px) dot change must still be reported
  const dot = PNG.sync.read(baseBuf);
  for (let y = 10; y < 13; y += 1) {
    for (let x = 10; x < 13; x += 1) {
      const off = (y * 32 + x) * 4;
      dot.data[off] = 0;
      dot.data[off + 1] = 0;
      dot.data[off + 2] = 0;
    }
  }
  assert.equal(diffPixels(baseBuf, PNG.sync.write(dot)).regions.length, 1);
});
