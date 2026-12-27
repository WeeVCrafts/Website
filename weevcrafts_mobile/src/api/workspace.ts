import { catalogOrigin } from './catalog.ts';
import { workspaceFor, type Role } from '../features/workspace/roles.ts';

export class WorkspaceError extends Error {
  readonly status: number;
  readonly code: string;
  readonly retryAfter?: number;

  constructor(message: string, status = 0, code = '', retryAfter?: number) {
    super(message);
    this.name = 'WorkspaceError';
    this.status = status;
    this.code = code;
    this.retryAfter = retryAfter;
  }
}

export type AccountSession = {
  token: string;
  expiresAt: number;
  userId: number;
  displayName: string;
  email?: string;
  phone?: string;
  phoneVerified?: boolean;
  hasAvatar?: boolean;
  hasPassword?: boolean;
  unreadCount?: number;
  csrfToken?: string;
  role: Role;
};

export function readSession(value: unknown): AccountSession | null {
  if (!value || typeof value !== 'object') return null;

  const data = value as {
    authenticated?: boolean;
    token?: string;
    expires_at?: string;
    csrf_token?: string;
    phone?: string;
    phone_verified?: boolean;
    has_avatar?: boolean;
    has_password?: boolean;
    unread_count?: number;
    user?: { id?: number; display_name?: string; email?: string; roles?: string[] };
    capabilities?: { role?: string };
  };
  const role = data.capabilities?.role;
  const user = data.user;
  const expiry = Date.parse(data.expires_at ?? '');
  if (
    !data.authenticated ||
    typeof data.token !== 'string' ||
    !data.token ||
    !role ||
    !workspaceFor(role) ||
    !Array.isArray(user?.roles) ||
    user.roles.length !== 1 ||
    user.roles[0] !== role ||
    typeof user.id !== 'number' ||
    !Number.isSafeInteger(user.id) ||
    user.id < 1 ||
    !Number.isFinite(expiry) ||
    expiry <= Date.now()
  ) {
    return null;
  }
  return {
    token: data.token,
    expiresAt: expiry,
    userId: user.id,
    displayName: typeof user.display_name === 'string' ? user.display_name : '',
    ...(typeof user.email === 'string' ? { email: user.email } : {}),
    ...(typeof data.phone === 'string' ? { phone: data.phone } : {}),
    ...(typeof data.phone_verified === 'boolean' ? { phoneVerified: data.phone_verified } : {}),
    ...(typeof data.has_avatar === 'boolean' ? { hasAvatar: data.has_avatar } : {}),
    ...(typeof data.has_password === 'boolean' ? { hasPassword: data.has_password } : {}),
    ...(typeof data.unread_count === 'number' ? { unreadCount: data.unread_count } : {}),
    ...(typeof data.csrf_token === 'string' ? { csrfToken: data.csrf_token } : {}),
    role: role as Role,
  };
}

export function requiresSignIn(error: unknown): boolean {
  return (
    error instanceof WorkspaceError &&
    (error.status === 401 || error.code === 'ROLE_CHANGED' || error.code === 'ROLE_ASSIGNMENT_REQUIRED')
  );
}

export function makeIdempotencyKey(prefix = 'mob'): string {
  const rand = Math.random().toString(36).slice(2, 10);
  return `${prefix}-${Date.now()}-${rand}`;
}

export type WorkspaceRequestOptions = {
  token?: string;
  method?: string;
  body?: object | FormData;
  headers?: Record<string, string>;
  signal?: AbortSignal;
  basePath?: '/api/v1/mobile' | '/api/v1';
  timeoutMs?: number;
};

export async function workspaceRequest<T>(
  path: string,
  options: WorkspaceRequestOptions = {},
): Promise<T> {
  const base = options.basePath ?? '/api/v1/mobile';
  const url = catalogOrigin() + base + path;
  const controller = new AbortController();
  const abort = () => controller.abort();
  if (options.signal?.aborted) abort();
  options.signal?.addEventListener('abort', abort, { once: true });
  const timer = setTimeout(abort, options.timeoutMs ?? 20_000);
  const headers: Record<string, string> = { Accept: 'application/json', ...options.headers };
  if (options.token) headers.Authorization = 'Bearer ' + options.token;

  let encodedBody: string | FormData | undefined;
  if (options.body) {
    if (typeof FormData !== 'undefined' && options.body instanceof FormData) {
      encodedBody = options.body;
    } else {
      headers['Content-Type'] = 'application/json';
      encodedBody = JSON.stringify(options.body);
    }
  }

  try {
    const response = await fetch(url, {
      method: options.method ?? 'GET',
      headers,
      body: encodedBody,
      credentials: 'omit',
      cache: 'no-store',
      signal: controller.signal,
    });
    const payload = await response.json().catch(() => null);
    if (!response.ok) {
      const retryHeader = response.headers.get('Retry-After');
      const retryAfter = retryHeader ? Number(retryHeader) : undefined;
      const errMsg =
        payload?.error?.message ??
        (typeof payload?.error === 'string' ? payload.error : null) ??
        'The server could not complete this request.';
      const errCode = payload?.error?.code ?? '';
      throw new WorkspaceError(errMsg, response.status, errCode, Number.isFinite(retryAfter) ? retryAfter : undefined);
    }
    if (!payload || !('data' in payload)) throw new WorkspaceError('The server sent an unexpected response.');
    return payload.data as T;
  } catch (error) {
    if (error instanceof WorkspaceError || options.signal?.aborted) throw error;
    throw new WorkspaceError('Could not reach WeevCrafts. Check your connection and try again.');
  } finally {
    clearTimeout(timer);
    options.signal?.removeEventListener('abort', abort);
  }
}

export async function workspaceRawRequest<T = unknown>(
  path: string,
  options: WorkspaceRequestOptions = {},
): Promise<T> {
  const base = options.basePath ?? '/api/v1/mobile';
  const url = catalogOrigin() + base + path;
  const controller = new AbortController();
  const abort = () => controller.abort();
  if (options.signal?.aborted) abort();
  options.signal?.addEventListener('abort', abort, { once: true });
  const timer = setTimeout(abort, options.timeoutMs ?? 20_000);
  const headers: Record<string, string> = { Accept: 'application/json', ...options.headers };
  if (options.token) headers.Authorization = 'Bearer ' + options.token;

  let encodedBody: string | FormData | undefined;
  if (options.body) {
    if (typeof FormData !== 'undefined' && options.body instanceof FormData) {
      encodedBody = options.body;
    } else {
      headers['Content-Type'] = 'application/json';
      encodedBody = JSON.stringify(options.body);
    }
  }

  try {
    const response = await fetch(url, {
      method: options.method ?? 'GET',
      headers,
      body: encodedBody,
      credentials: 'omit',
      cache: 'no-store',
      signal: controller.signal,
    });
    const payload = await response.json().catch(() => null);
    if (!response.ok) {
      const errMsg =
        payload?.error?.message ??
        (typeof payload?.error === 'string' ? payload.error : null) ??
        'The server could not complete this request.';
      throw new WorkspaceError(errMsg, response.status, payload?.error?.code ?? '');
    }
    return payload as T;
  } catch (error) {
    if (error instanceof WorkspaceError || options.signal?.aborted) throw error;
    throw new WorkspaceError('Could not reach WeevCrafts. Check your connection and try again.');
  } finally {
    clearTimeout(timer);
    options.signal?.removeEventListener('abort', abort);
  }
}

// A remembered session lasts 30 days, longer than the signed 32-bit timer limit.
export function watchExpiry(expiresAt: number, expire: () => void) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const schedule = () => {
    const remaining = expiresAt - Date.now();
    if (remaining <= 0) { expire(); return; }
    timer = setTimeout(schedule, Math.min(remaining, 86_400_000));
  };
  schedule();
  return () => clearTimeout(timer);
}
