import { api, ApiException } from '../../core/api/client';

interface PresignedUploadResponse {
  publicUrl?: unknown;
  uploadUrl?: unknown;
  uploadHeaders?: unknown;
}

export const MAX_UPLOAD_IMAGE_DIMENSION = 1280;
export const MAX_UPLOAD_IMAGE_BYTES = 400_000;
export const UPLOAD_IMAGE_JPEG_QUALITY = 0.85;

function canvasToJpeg(canvas: HTMLCanvasElement, quality: number): Promise<Blob | null> {
  return new Promise((resolve) => {
    canvas.toBlob((blob) => resolve(blob), 'image/jpeg', quality);
  });
}

async function decodeImageForOptimization(
  file: Blob | File,
): Promise<{ width: number; height: number; draw: (ctx: CanvasRenderingContext2D, w: number, h: number) => void; cleanup: () => void } | null> {
  if (typeof createImageBitmap === 'function') {
    try {
      const bitmap = await createImageBitmap(file);
      return {
        width: bitmap.width,
        height: bitmap.height,
        draw: (ctx, w, h) => ctx.drawImage(bitmap, 0, 0, w, h),
        cleanup: () => {
          if (typeof bitmap.close === 'function') bitmap.close();
        },
      };
    } catch {
      // Fallback to HTMLImageElement below
    }
  }
  if (typeof Image === 'undefined' || typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
    return null;
  }
  const objectUrl = URL.createObjectURL(file);
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error('Image load failed'));
      el.src = objectUrl;
    });
    return {
      width: img.naturalWidth,
      height: img.naturalHeight,
      draw: (ctx, w, h) => ctx.drawImage(img, 0, 0, w, h),
      cleanup: () => URL.revokeObjectURL(objectUrl),
    };
  } catch {
    URL.revokeObjectURL(objectUrl);
    return null;
  }
}

/**
 * Resizes and compresses large images client-side (longest side <= 1280px,
 * JPEG quality 0.85) when dimension > 1280px or size > 400KB.
 * Safely falls back to the original blob in non-browser runtimes or on error.
 */
export async function optimizeImageForUpload(
  file: Blob | File,
  contentType: string,
): Promise<{ blob: Blob; contentType: string }> {
  if (typeof document === 'undefined') {
    return { blob: file, contentType };
  }
  const decoded = await decodeImageForOptimization(file);
  if (!decoded) {
    return { blob: file, contentType };
  }
  try {
    const { width, height } = decoded;
    if (width <= 0 || height <= 0) {
      return { blob: file, contentType };
    }
    const longest = Math.max(width, height);
    if (longest <= MAX_UPLOAD_IMAGE_DIMENSION && file.size <= MAX_UPLOAD_IMAGE_BYTES) {
      return { blob: file, contentType };
    }
    const scale = longest > MAX_UPLOAD_IMAGE_DIMENSION ? MAX_UPLOAD_IMAGE_DIMENSION / longest : 1;
    const targetW = Math.max(1, Math.round(width * scale));
    const targetH = Math.max(1, Math.round(height * scale));
    const canvas = document.createElement('canvas');
    canvas.width = targetW;
    canvas.height = targetH;
    const ctx = canvas.getContext('2d');
    if (!ctx) {
      return { blob: file, contentType };
    }
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, targetW, targetH);
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    decoded.draw(ctx, targetW, targetH);
    const optimized = await canvasToJpeg(canvas, UPLOAD_IMAGE_JPEG_QUALITY);
    if (!optimized) {
      return { blob: file, contentType };
    }
    return { blob: optimized, contentType: 'image/jpeg' };
  } catch {
    return { blob: file, contentType };
  } finally {
    decoded.cleanup();
  }
}

/**
 * Uploads an image straight to provider storage via a presigned URL:
 * 1. Optimize oversized images client-side (<= 1280px, JPEG 0.85)
 * 2. POST /v1/uploads/image -> { publicUrl, uploadUrl, uploadHeaders }
 * 3. PUT the file to uploadUrl
 * 4. Return publicUrl for use as a reference image.
 */
export async function uploadImageViaPresignedUrl(
  file: Blob | File,
  contentType: string,
): Promise<string> {
  const optimized = await optimizeImageForUpload(file, contentType);
  let presigned: PresignedUploadResponse;
  try {
    presigned = await api.post<PresignedUploadResponse>('/v1/uploads/image', {
      contentType: optimized.contentType,
    });
  } catch (error) {
    if (error instanceof ApiException) throw error;
    throw new ApiException('เริ่มอัปโหลดรูปไม่สำเร็จ กรุณาลองอีกครั้ง');
  }

  const uploadUrl = typeof presigned.uploadUrl === 'string' ? presigned.uploadUrl : '';
  const publicUrl = typeof presigned.publicUrl === 'string' ? presigned.publicUrl : '';
  if (uploadUrl.length === 0 || publicUrl.length === 0) {
    throw new ApiException('ได้รับลิงก์อัปโหลดไม่ครบถ้วน กรุณาลองอีกครั้ง');
  }

  const headers: Record<string, string> = {};
  if (
    presigned.uploadHeaders &&
    typeof presigned.uploadHeaders === 'object' &&
    !Array.isArray(presigned.uploadHeaders)
  ) {
    for (const [key, value] of Object.entries(presigned.uploadHeaders)) {
      if (typeof value === 'string') headers[key] = value;
    }
  }

  let response: Response;
  try {
    response = await fetch(uploadUrl, {
      method: 'PUT',
      headers,
      body: optimized.blob,
    });
  } catch {
    throw new ApiException('อัปโหลดรูปไม่สำเร็จ กรุณาตรวจสอบอินเทอร์เน็ตแล้วลองอีกครั้ง');
  }
  if (!response.ok) {
    throw new ApiException('อัปโหลดรูปไม่สำเร็จ กรุณาลองอีกครั้ง');
  }
  return publicUrl;
}

/**
 * Uploads a WAV voice reference audio straight to provider storage via a
 * presigned URL:
 * 1. POST /v1/uploads/audio -> { publicUrl, uploadUrl, uploadHeaders }
 * 2. PUT the file to uploadUrl
 * 3. Return publicUrl for use as `@Audio1` / `voice_audio`.
 */
export async function uploadAudioViaPresignedUrl(
  file: Blob | File,
  contentType = 'audio/wav',
): Promise<string> {
  let presigned: PresignedUploadResponse;
  try {
    presigned = await api.post<PresignedUploadResponse>('/v1/uploads/audio', {
      contentType,
    });
  } catch (error) {
    if (error instanceof ApiException) throw error;
    throw new ApiException('เริ่มอัปโหลดไฟล์เสียงไม่สำเร็จ กรุณาลองอีกครั้ง');
  }

  const uploadUrl = typeof presigned.uploadUrl === 'string' ? presigned.uploadUrl : '';
  const publicUrl = typeof presigned.publicUrl === 'string' ? presigned.publicUrl : '';
  if (uploadUrl.length === 0 || publicUrl.length === 0) {
    throw new ApiException('ได้รับลิงก์อัปโหลดไฟล์เสียงไม่ครบถ้วน กรุณาลองอีกครั้ง');
  }

  const headers: Record<string, string> = {};
  if (
    presigned.uploadHeaders &&
    typeof presigned.uploadHeaders === 'object' &&
    !Array.isArray(presigned.uploadHeaders)
  ) {
    for (const [key, value] of Object.entries(presigned.uploadHeaders)) {
      if (typeof value === 'string') headers[key] = value;
    }
  }

  let response: Response;
  try {
    response = await fetch(uploadUrl, {
      method: 'PUT',
      headers,
      body: file,
    });
  } catch {
    throw new ApiException('อัปโหลดไฟล์เสียงไม่สำเร็จ กรุณาตรวจสอบอินเทอร์เน็ตแล้วลองอีกครั้ง');
  }
  if (!response.ok) {
    throw new ApiException('อัปโหลดไฟล์เสียงไม่สำเร็จ กรุณาลองอีกครั้ง');
  }
  return publicUrl;
}

export const MAX_REFERENCE_VIDEO_BYTES = 50 * 1024 * 1024;

/**
 * Uploads an MP4 reference video straight to provider storage via a
 * presigned URL:
 * 1. POST /v1/uploads/video -> { publicUrl, uploadUrl, uploadHeaders }
 * 2. PUT the file to uploadUrl
 * 3. Return publicUrl for use as `@VideoN` / `video_urls`.
 */
export async function uploadVideoViaPresignedUrl(file: File): Promise<string> {
  const isMp4 =
    file.type.toLowerCase() === 'video/mp4' || /\.mp4$/i.test(file.name);
  if (!isMp4) {
    throw new ApiException('รองรับเฉพาะไฟล์วิดีโอ .mp4 เท่านั้น');
  }
  if (file.size === 0) {
    throw new ApiException('ไฟล์วิดีโอว่างเปล่า กรุณาเลือกไฟล์ใหม่');
  }
  if (file.size > MAX_REFERENCE_VIDEO_BYTES) {
    throw new ApiException('ไฟล์วิดีโอใหญ่เกินไป (สูงสุด 50 MB)');
  }

  let presigned: PresignedUploadResponse;
  try {
    presigned = await api.post<PresignedUploadResponse>('/v1/uploads/video', {
      contentType: 'video/mp4',
    });
  } catch (error) {
    if (error instanceof ApiException) throw error;
    throw new ApiException('เริ่มอัปโหลดไฟล์วิดีโอไม่สำเร็จ กรุณาลองอีกครั้ง');
  }

  const uploadUrl = typeof presigned.uploadUrl === 'string' ? presigned.uploadUrl : '';
  const publicUrl = typeof presigned.publicUrl === 'string' ? presigned.publicUrl : '';
  if (uploadUrl.length === 0 || publicUrl.length === 0) {
    throw new ApiException('ได้รับลิงก์อัปโหลดไฟล์วิดีโอไม่ครบถ้วน กรุณาลองอีกครั้ง');
  }

  const headers: Record<string, string> = {};
  if (
    presigned.uploadHeaders &&
    typeof presigned.uploadHeaders === 'object' &&
    !Array.isArray(presigned.uploadHeaders)
  ) {
    for (const [key, value] of Object.entries(presigned.uploadHeaders)) {
      if (typeof value === 'string') headers[key] = value;
    }
  }

  let response: Response;
  try {
    response = await fetch(uploadUrl, {
      method: 'PUT',
      headers,
      body: file,
    });
  } catch {
    throw new ApiException('อัปโหลดไฟล์วิดีโอไม่สำเร็จ กรุณาตรวจสอบอินเทอร์เน็ตแล้วลองอีกครั้ง');
  }
  if (!response.ok) {
    throw new ApiException('อัปโหลดไฟล์วิดีโอไม่สำเร็จ กรุณาลองอีกครั้ง');
  }
  return publicUrl;
}
