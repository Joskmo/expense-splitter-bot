const localByteLimit = 20 * 1024 * 1024;
const uploadByteLimit = 10 * 1024 * 1024;
const maxPixels = 16_000_000;
const maxSide = 8192;
const pngSignature = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

export class PhotoError extends Error {
  constructor(readonly kind: 'invalid' | 'unsupported') {
    super(kind);
  }
}

export function acceptsPhoto(file: Pick<File, 'size' | 'type'>): boolean {
  return file.size > 0 && file.size <= localByteLimit &&
    (!file.type || file.type === 'image/png' || file.type === 'image/jpeg');
}

export function photoSize(width: number, height: number): { width: number; height: number } {
  const scale = Math.min(1, maxSide / Math.max(width, height), Math.sqrt(maxPixels / (width * height)));
  return {
    width: Math.max(1, Math.floor(width * scale)),
    height: Math.max(1, Math.floor(height * scale)),
  };
}

function checkAbort(signal: AbortSignal) {
  if (signal.aborted) throw new Error('aborted');
}

async function decodePhoto(file: File, signal: AbortSignal): Promise<ImageBitmap> {
  if (!acceptsPhoto(file)) throw new PhotoError('invalid');
  const head = new Uint8Array(await file.slice(0, pngSignature.length).arrayBuffer());
  checkAbort(signal);
  const mime = pngSignature.every((byte, i) => byte === head[i]) ? 'image/png' :
    head[0] === 0xff && head[1] === 0xd8 && head[2] === 0xff ? 'image/jpeg' : null;
  if (!mime) throw new PhotoError('invalid');
  if (typeof createImageBitmap !== 'function') throw new PhotoError('unsupported');

  try {
    // Decode the local bytes using the verified format, without an image URL or a CSP exception.
    return await createImageBitmap(file.slice(0, file.size, mime), { imageOrientation: 'from-image' });
  } catch {
    checkAbort(signal);
    throw new PhotoError('invalid');
  }
}

async function encodePhoto(bitmap: ImageBitmap, width: number, height: number, signal: AbortSignal): Promise<Blob> {
  const canvas = document.createElement('canvas');
  try {
    const context = canvas.getContext('2d', { alpha: false });
    if (!context) throw new PhotoError('unsupported');
    for (const scale of [1, 0.85, 0.7, 0.5]) {
      checkAbort(signal);
      canvas.width = Math.max(1, Math.floor(width * scale));
      canvas.height = Math.max(1, Math.floor(height * scale));
      context.imageSmoothingQuality = 'high';
      context.fillStyle = '#fff';
      context.fillRect(0, 0, canvas.width, canvas.height);
      context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);

      for (const quality of [0.94, 0.88, 0.8]) {
        checkAbort(signal);
        const jpeg = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', quality));
        checkAbort(signal);
        // Some WebViews can only encode smaller canvases.
        if (!jpeg || !jpeg.size) break;
        if (jpeg.type !== 'image/jpeg') throw new PhotoError('unsupported');
        if (jpeg.size <= uploadByteLimit) return jpeg;
      }
    }
    throw new PhotoError('unsupported');
  } finally {
    canvas.width = canvas.height = 0;
  }
}

async function preparePhoto(file: File, signal: AbortSignal): Promise<Blob> {
  const bitmap = await decodePhoto(file, signal);
  try {
    checkAbort(signal);
    if (!bitmap.width || !bitmap.height) throw new PhotoError('invalid');
    const { width, height } = photoSize(bitmap.width, bitmap.height);
    if (file.size <= uploadByteLimit && width === bitmap.width && height === bitmap.height) return file;
    return await encodePhoto(bitmap, width, height, signal);
  } finally {
    bitmap.close();
  }
}

function readBase64(blob: Blob, signal: AbortSignal): Promise<string> {
  return new Promise((resolve, reject) => {
    checkAbort(signal);
    const reader = new FileReader();
    const abort = () => reader.abort();
    signal.addEventListener('abort', abort, { once: true });
    reader.onloadend = () => signal.removeEventListener('abort', abort);
    reader.onabort = () => reject(new Error('aborted'));
    reader.onerror = () => reject(new PhotoError('unsupported'));
    reader.onload = () => {
      const data = typeof reader.result === 'string' ? reader.result : '';
      const comma = data.indexOf(',');
      if (comma < 0 || comma === data.length - 1) reject(new PhotoError('unsupported'));
      else resolve(data.slice(comma + 1));
    };
    try {
      reader.readAsDataURL(blob);
    } catch (error) {
      signal.removeEventListener('abort', abort);
      reject(error);
    }
  });
}

export async function imagePayload(file: File, signal: AbortSignal): Promise<string> {
  checkAbort(signal);
  try {
    const blob = await preparePhoto(file, signal);
    const base64 = await readBase64(blob, signal);
    checkAbort(signal);
    return base64;
  } catch (error) {
    checkAbort(signal);
    if (error instanceof PhotoError) throw error;
    throw new PhotoError('unsupported');
  }
}
