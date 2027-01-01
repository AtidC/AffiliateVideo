import {
  getFreshIdToken,
  isFirebaseAuthEnabled,
  signOutSession,
} from '../auth/firebaseAuth';

/// Base URL of the Go backend. Override with VITE_API_BASE_URL=...
export const apiBaseUrl =
  import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8080';

/// Demo user id sent as X-User-ID until Firebase Auth is wired.
export const demoUserId = import.meta.env.VITE_DEMO_USER_ID ?? 'demo-user';

export class ApiException extends Error {
  code?: string;
  statusCode?: number;

  constructor(message: string, options?: { code?: string; statusCode?: number }) {
    super(message);
    this.name = 'ApiException';
    this.code = options?.code;
    this.statusCode = options?.statusCode;
  }
}

async function buildHeaders(forceRefresh = false): Promise<Record<string, string>> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
  };
  if (isFirebaseAuthEnabled()) {
    const token = await getFreshIdToken(forceRefresh);
    if (token) {
      headers.Authorization = `Bearer ${token}`;
    }
  } else {
    headers['X-User-ID'] = demoUserId;
  }
  return headers;
}

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  signal?: AbortSignal,
  isRetry = false,
): Promise<T> {
  const headers = await buildHeaders(isRetry);
  let response: Response;
  try {
    response = await fetch(`${apiBaseUrl}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      throw error;
    }
    throw new ApiException(
      'เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาลองใหม่อีกครั้ง',
    );
  }

  if (response.status === 401 && isFirebaseAuthEnabled()) {
    if (!isRetry) {
      const refreshed = await getFreshIdToken(true);
      if (refreshed) {
        return request<T>(method, path, body, signal, true);
      }
    }
    signOutSession();
  }

  let data: unknown = null;
  const text = await response.text();
  if (text.length > 0) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }

  if (!response.ok) {
    let code: string | undefined;
    let message: string | undefined;
    if (data && typeof data === 'object' && 'error' in data) {
      const error = (data as { error?: unknown }).error;
      if (error && typeof error === 'object') {
        const e = error as { code?: unknown; message?: unknown };
        if (typeof e.code === 'string') code = e.code;
        if (typeof e.message === 'string') message = e.message;
      }
    }
    throw new ApiException(message ?? 'เกิดข้อผิดพลาด กรุณาลองอีกครั้ง', {
      code,
      statusCode: response.status,
    });
  }

  return (data ?? {}) as T;
}

async function postFormBlob(
  path: string,
  formData: FormData,
  signal?: AbortSignal,
  isRetry = false,
): Promise<Blob> {
  const headers: Record<string, string> = {};
  if (isFirebaseAuthEnabled()) {
    const token = await getFreshIdToken(isRetry);
    if (token) headers.Authorization = `Bearer ${token}`;
  } else {
    headers['X-User-ID'] = demoUserId;
  }

  let response: Response;
  try {
    response = await fetch(`${apiBaseUrl}${path}`, {
      method: 'POST',
      headers,
      body: formData,
      signal,
    });
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error;
    throw new ApiException('เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาลองใหม่อีกครั้ง');
  }

  if (response.status === 401 && isFirebaseAuthEnabled()) {
    if (!isRetry) {
      const refreshed = await getFreshIdToken(true);
      if (refreshed) return postFormBlob(path, formData, signal, true);
    }
    signOutSession();
  }

  if (!response.ok) {
    let message = 'Export ไม่สำเร็จ กรุณาลองอีกครั้ง';
    try {
      const text = await response.text();
      const parsed = JSON.parse(text) as { error?: { message?: string } };
      if (parsed?.error?.message) message = parsed.error.message;
    } catch {
      // Keep default message.
    }
    throw new ApiException(message, { statusCode: response.status });
  }
  return response.blob();
}

export const api = {
  get: <T>(path: string, signal?: AbortSignal) => request<T>('GET', path, undefined, signal),
  post: <T>(path: string, body?: unknown, signal?: AbortSignal) =>
    request<T>('POST', path, body, signal),
  patch: <T>(path: string, body?: unknown, signal?: AbortSignal) =>
    request<T>('PATCH', path, body, signal),
  delete: <T>(path: string, signal?: AbortSignal) => request<T>('DELETE', path, undefined, signal),
  postFormBlob,
};
