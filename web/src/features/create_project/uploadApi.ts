import { api, ApiException } from '../../core/api/client';

interface PresignedUploadResponse {
  publicUrl?: unknown;
  uploadUrl?: unknown;
  uploadHeaders?: unknown;
}

/**
 * Uploads an image straight to provider storage via a presigned URL:
 * 1. POST /v1/uploads/image -> { publicUrl, uploadUrl, uploadHeaders }
 * 2. PUT the file to uploadUrl
 * 3. Return publicUrl for use as a reference image.
 */
export async function uploadImageViaPresignedUrl(
  file: Blob | File,
  contentType: string,
): Promise<string> {
  let presigned: PresignedUploadResponse;
  try {
    presigned = await api.post<PresignedUploadResponse>('/v1/uploads/image', {
      contentType,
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
      body: file,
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
