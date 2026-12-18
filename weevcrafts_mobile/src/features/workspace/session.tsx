import { useQuery, useQueryClient } from '@tanstack/react-query';
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { AppState } from 'react-native';
import {
  readSession,
  requiresSignIn,
  workspaceRawRequest,
  workspaceRequest,
  WorkspaceError,
  type AccountSession,
  type WorkspaceRequestOptions,
} from '@/api/workspace';
import { deleteSecureItem, getSecureItem, setSecureItem, STORAGE_KEYS } from '@/platform/storage';

type ActiveAccount = AccountSession & { generation: number };
type RequestOptions = Omit<WorkspaceRequestOptions, 'token'>;

type SessionContextValue = {
  account: ActiveAccount | null;
  booting: boolean;
  sessionNotice: string;
  guestCartToken: string | null;
  setGuestCartToken: (token: string | null) => Promise<void>;
  signIn: (identifier: string, password: string, remember?: boolean) => Promise<void>;
  adoptSession: (payload: unknown) => Promise<void>;
  refreshSession: () => Promise<void>;
  signOut: () => Promise<void>;
  request: <T>(path: string, options?: RequestOptions) => Promise<T>;
  requestRaw: <T = unknown>(path: string, options?: RequestOptions) => Promise<T>;
  guestRequest: <T = unknown>(path: string, options?: RequestOptions) => Promise<T>;
};

const SessionContext = createContext<SessionContextValue | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const client = useQueryClient();
  const [account, setAccount] = useState<ActiveAccount | null>(null);
  const [booting, setBooting] = useState(true);
  const [sessionNotice, setNotice] = useState('');
  const [guestCartToken, setGuestCartState] = useState<string | null>(null);
  const active = useRef<ActiveAccount | null>(null);
  const nextGeneration = useRef(0);

  const setGuestCartToken = useCallback(async (token: string | null) => {
    setGuestCartState(token);
    if (token) await setSecureItem(STORAGE_KEYS.guestCartToken, token);
    else await deleteSecureItem(STORAGE_KEYS.guestCartToken);
  }, []);

  const clearAccount = useCallback(
    (session: ActiveAccount, notice = '') => {
      if (active.current !== session) return;
      active.current = null;
      setAccount(null);
      setNotice(notice);
      void deleteSecureItem(STORAGE_KEYS.sessionToken);
      const keys = { queryKey: ['workspace', session.generation] };
      void client.cancelQueries(keys).finally(() => {
        client.removeQueries(keys);
      });
    },
    [client],
  );

  const adoptSession = useCallback(async (payload: unknown) => {
    const session = readSession(payload);
    if (!session) throw new WorkspaceError('This account does not have an active WeevCrafts role.');
    const current = { ...session, generation: ++nextGeneration.current };
    active.current = current;
    setAccount(current);
    setNotice('');
    await setSecureItem(STORAGE_KEYS.sessionToken, session.token);
    if (session.role === 'customer') {
      await setGuestCartToken(null);
    }
  }, [setGuestCartToken]);

  useEffect(() => {
    let mounted = true;
    (async () => {
      try {
        const [savedToken, savedGuestCart] = await Promise.all([
          getSecureItem(STORAGE_KEYS.sessionToken),
          getSecureItem(STORAGE_KEYS.guestCartToken),
        ]);
        if (mounted && savedGuestCart) setGuestCartState(savedGuestCart);
        if (savedToken) {
          const payload = await workspaceRequest<unknown>('/auth/session', {
            token: savedToken,
            timeoutMs: 4500,
          });
          const restored = readSession(payload);
          if (mounted && restored) {
            const current = { ...restored, generation: ++nextGeneration.current };
            active.current = current;
            setAccount(current);
            await setSecureItem(STORAGE_KEYS.sessionToken, restored.token);
          } else {
            await deleteSecureItem(STORAGE_KEYS.sessionToken);
          }
        }
      } catch {
        // Offline or expired at startup; keep guest state clean without crashing.
      } finally {
        if (mounted) setBooting(false);
      }
    })();
    return () => {
      mounted = false;
    };
  }, []);

  const signIn = useCallback(
    async (identifier: string, password: string, remember = true) => {
      const headers: Record<string, string> = {};
      if (guestCartToken) headers['X-Weevcrafts-Guest-Cart'] = guestCartToken;
      const payload = await workspaceRequest<unknown>('/auth/login', {
        method: 'POST',
        headers,
        body: { identifier: identifier.trim(), password, remember },
      });
      await adoptSession(payload);
    },
    [adoptSession, guestCartToken],
  );

  const signOut = useCallback(async () => {
    const session = active.current;
    if (!session) return;
    try {
      await workspaceRawRequest('/push', { token: session.token, method: 'DELETE' }).catch(() => null);
      await workspaceRequest('/auth/logout', { token: session.token, method: 'POST' });
    } finally {
      clearAccount(session);
    }
  }, [clearAccount]);

  const request = useCallback(
    async <T,>(path: string, options: RequestOptions = {}) => {
      const session = active.current ?? account;
      if (!session || session.expiresAt <= Date.now()) {
        if (session) clearAccount(session, 'Your session ended. Sign in again.');
        throw new WorkspaceError('Sign in to continue.', 401);
      }
      try {
        const data = await workspaceRequest<T>(path, { ...options, token: session.token });
        if (active.current !== session) throw new WorkspaceError('Sign in to continue.', 401);
        return data;
      } catch (error) {
        if (requiresSignIn(error)) clearAccount(session, 'Your session ended. Sign in again.');
        throw error;
      }
    },
    [account, clearAccount],
  );

  const requestRaw = useCallback(
    async <T = unknown,>(path: string, options: RequestOptions = {}) => {
      const session = active.current ?? account;
      if (!session || session.expiresAt <= Date.now()) {
        if (session) clearAccount(session, 'Your session ended. Sign in again.');
        throw new WorkspaceError('Sign in to continue.', 401);
      }
      try {
        const data = await workspaceRawRequest<T>(path, { ...options, token: session.token });
        if (active.current !== session) throw new WorkspaceError('Sign in to continue.', 401);
        return data;
      } catch (error) {
        if (requiresSignIn(error)) clearAccount(session, 'Your session ended. Sign in again.');
        throw error;
      }
    },
    [account, clearAccount],
  );

  const guestRequest = useCallback(
    async <T = unknown,>(path: string, options: RequestOptions = {}) => {
      const session = active.current;
      const headers: Record<string, string> = { ...options.headers };
      if (!session && guestCartToken) headers['X-Weevcrafts-Guest-Cart'] = guestCartToken;
      const payload = await workspaceRawRequest<{ data: T; guest_token?: string }>(path, {
        ...options,
        ...(session ? { token: session.token } : {}),
        headers,
      });
      if (!session && payload?.guest_token && payload.guest_token !== guestCartToken) {
        await setGuestCartToken(payload.guest_token);
      }
      return payload.data;
    },
    [guestCartToken, setGuestCartToken],
  );

  const refreshSession = useCallback(async () => {
    const session = active.current;
    if (!session) return;
    try {
      const payload = await request<unknown>('/auth/session');
      const current = readSession(payload);
      if (!current || current.role !== session.role || current.userId !== session.userId) {
        clearAccount(session, 'Your session ended. Sign in again.');
        return;
      }
      const updated = { ...current, generation: session.generation };
      active.current = updated;
      setAccount(updated);
    } catch {
      // Transient offline errors handled by individual requests.
    }
  }, [clearAccount, request]);

  useEffect(() => {
    if (!account) return;
    const timer = setTimeout(
      () => clearAccount(account, 'Your session ended. Sign in again.'),
      Math.max(0, account.expiresAt - Date.now()),
    );
    let pending = false;
    const listener = AppState.addEventListener('change', (state) => {
      if (state !== 'active' || pending || active.current !== account) return;
      pending = true;
      void refreshSession().finally(() => {
        pending = false;
      });
    });
    return () => {
      clearTimeout(timer);
      listener.remove();
    };
  }, [account, clearAccount, refreshSession]);

  return (
    <SessionContext.Provider
      value={{
        account,
        booting,
        sessionNotice,
        guestCartToken,
        setGuestCartToken,
        signIn,
        adoptSession,
        refreshSession,
        signOut,
        request,
        requestRaw,
        guestRequest,
      }}
    >
      {children}
    </SessionContext.Provider>
  );
}

export function useAccount() {
  const state = useContext(SessionContext);
  if (!state) throw new Error('SessionProvider is missing.');
  return state;
}

export function useWorkspaceQuery<T>(path: string, enabled = true) {
  const { account, request } = useAccount();
  return useQuery({
    queryKey: ['workspace', account?.generation, path],
    queryFn: ({ signal }) => request<T>(path, { signal }),
    enabled: !!account && enabled,
    gcTime: 0,
  });
}
