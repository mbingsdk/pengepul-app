import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

const css = readFileSync(new URL('./tokens.css', import.meta.url), 'utf8');
const android = readFileSync(
  new URL(
    '../../../android/app/src/main/java/id/lame/app/ui/designsystem/Tokens.kt',
    import.meta.url,
  ),
  'utf8',
);
const colors = Object.fromEntries(
  [...css.matchAll(/--color-([\w-]+): #(\w{6});/g)].map((m) => [m[1], m[2]]),
);
function luminance(hex: string) {
  const channels = hex.match(/../g)!.map((v) => {
    const n = parseInt(v, 16) / 255;
    return n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4;
  });
  return channels[0] * 0.2126 + channels[1] * 0.7152 + channels[2] * 0.0722;
}
function contrast(a: string, b: string) {
  const values = [luminance(colors[a]), luminance(colors[b])].sort(
    (x, y) => y - x,
  );
  return (values[0] + 0.05) / (values[1] + 0.05);
}

describe('shared Lame accessible palette', () => {
  it('keeps Android and web base colors aligned', () => {
    const native = Object.fromEntries(
      [...android.matchAll(/val (\w+) = Color\(0xFF(\w{6})\)/g)].map((m) => [
        m[1],
        m[2].toLowerCase(),
      ]),
    );
    for (const [key, value] of Object.entries(native)) {
      expect(
        colors[key.replace(/[A-Z]/g, (v) => `-${v.toLowerCase()}`)],
        key,
      ).toBe(value);
    }
  });
  it('provides at least 4.5:1 for all supported normal text pairs', () => {
    const pairs = [
      ['text-primary', 'canvas'],
      ['text-secondary', 'canvas'],
      ['text-secondary', 'surface'],
      ['text-secondary', 'surface-soft'],
      ['on-brand', 'brand'],
      ['on-brand', 'brand-pressed'],
      ['surface', 'danger'],
      ['info', 'info-soft'],
      ['success-text', 'success-soft'],
      ['warning-text', 'warning-soft'],
      ['danger', 'danger-soft'],
      ['on-primary', 'primary'],
      ['on-primary', 'primary-pressed'],
      ['primary-pressed', 'primary-soft'],
    ];
    for (const [fg, bg] of pairs)
      expect(contrast(fg, bg), `${fg} on ${bg}`).toBeGreaterThanOrEqual(4.5);
  });
  it('keeps input boundaries and focus indicators above 3:1', () => {
    for (const bg of ['surface', 'canvas']) {
      expect(contrast('control-border', bg)).toBeGreaterThanOrEqual(3);
      expect(contrast('brand', bg)).toBeGreaterThanOrEqual(3);
      expect(contrast('primary', bg)).toBeGreaterThanOrEqual(3);
    }
  });
});
