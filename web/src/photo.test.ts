import { describe, expect, it } from 'vitest';
import { acceptsPhoto, photoSize } from './photo';

const MAX_PHOTO_BYTES = 20 * 1024 * 1024;

describe('acceptsPhoto', () => {
  describe.each([
    { label: 'JPEG', type: 'image/jpeg' },
    { label: 'PNG', type: 'image/png' },
    { label: 'empty MIME', type: '' },
  ])('$label', ({ type }) => {
    it.each([
      { size: -1, accepted: false },
      { size: 0, accepted: false },
      { size: 1, accepted: true },
      { size: MAX_PHOTO_BYTES, accepted: true },
      { size: MAX_PHOTO_BYTES + 1, accepted: false },
    ])('returns $accepted for $size bytes', ({ size, accepted }) => {
      expect(acceptsPhoto({ size, type })).toBe(accepted);
    });
  });

  it.each(['image/gif', 'image/webp', 'application/pdf'])(
    'rejects unsupported MIME type %s even at a valid size',
    (type) => {
      expect(acceptsPhoto({ size: 1024, type })).toBe(false);
    },
  );
});

describe('photoSize', () => {
  it('keeps a 2480 × 3508 scan unchanged', () => {
    expect(photoSize(2480, 3508)).toEqual({ width: 2480, height: 3508 });
  });

  it.each([
    { width: 1, height: 1 },
    { width: 8064, height: 6048 },
    { width: 12_000, height: 600 },
    { width: 600, height: 12_000 },
    { width: 30_000, height: 1 },
    { width: 1, height: 30_000 },
  ])('fits $width × $height without upscaling or distorting it', ({ width, height }) => {
    const result = photoSize(width, height);

    expect(result.width).toBeGreaterThan(0);
    expect(result.height).toBeGreaterThan(0);
    expect(result.width).toBeLessThanOrEqual(width);
    expect(result.height).toBeLessThanOrEqual(height);
    expect(result.width * result.height).toBeLessThanOrEqual(16_000_000);
    expect(Math.max(result.width, result.height)).toBeLessThanOrEqual(8192);

    // Allow one output pixel of rounding on the shorter side.
    const aspectError = Math.abs(result.width * height - result.height * width);
    expect(aspectError).toBeLessThanOrEqual(Math.max(width, height));
  });
});
