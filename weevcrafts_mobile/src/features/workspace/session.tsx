import { useQuery, useQueryClient } from '@tanstack/react-query';
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { AppState } from 'react-native';
import {
  readSession,
  watchExpiry,
  requiresSignIn,
  workspaceRawRequest,
  workspaceRequest,
  WorkspaceError,
  type AccountSession,
  type WorkspaceRequestOptions,
} from '@/api/workspace';
import { subscribeTokenRefresh } from '@/platform/notifications';
import { deleteSecureItem, getSecureItem, setSecureItem, STORAGE_KEYS } from '@/platform/storage';
import type { SupportedLanguage } from '@/i18n';

type ActiveAccount = AccountSession & { generation: number };
type RequestOptions = Omit<WorkspaceRequestOptions, 'token'>;

type SessionContextValue = {
  account: ActiveAccount | null;
  booting: boolean;
  sessionNotice: string;
  avatarVersion: number;
  bumpAvatarVersion: () => void;
  guestCartToken: string | null;
  setGuestCartToken: (token: string | null) => Promise<void>;
  preferredLanguage: SupportedLanguage;
  setPreferredLanguage: (language: SupportedLanguage) => Promise<void>;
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
  const [avatarVersion, setAvatarVersion] = useState(0);
  const bumpAvatarVersion = useCallback(() => setAvatarVersion((v) => v + 1), []);
  const [guestCartToken, setGuestCartState] = useState<string | null>(null);
  const [preferredLanguage, setPreferredLanguageState] = useState<SupportedLanguage>('en');
  const active = useRef<ActiveAccount | null>(null);
  const nextGeneration = useRef(0);

  const setGuestCartToken = useCallback(async (token: string | null) => {
    setGuestCartState(token);
    if (token) await setSecureItem(STORAGE_KEYS.guestCartToken, token);
    else await deleteSecureItem(STORAGE_KEYS.guestCartToken);
  }, []);

  const setPreferredLanguage = useCallback(async (language: SupportedLanguage) => {
    setPreferredLanguageState(language);
    await setSecureItem(STORAGE_KEYS.preferredLanguage, language);
  }, []);

  const clearAccount = useCallback(
    (session: ActiveAccount, notice = '') => {
      if (active.current !== session) return;
      active.current = null;
      setAccount(null);
      setNotice(notice);
      void deleteSecureItem(STORAGE_KEYS.sessionToken);
      // Remove only this identity's cached data. A new sign-in can occur while cancellation settles.
      for (const queryKey of [
        ['workspace', session.generation], ['cart', session.generation],
        ['bootstrap', session.generation], ['makers', 'preview', session.generation],
        ['makers', 'directory', session.generation],
      ]) {
        client.removeQueries({ queryKey });
      }
      client.removeQueries({ predicate: (q) => q.queryKey[0] === 'maker' && q.queryKey[2] === session.userId });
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
        const [savedToken, savedGuestCart, savedLanguage] = await Promise.all([
          getSecureItem(STORAGE_KEYS.sessionToken),
          getSecureItem(STORAGE_KEYS.guestCartToken),
          getSecureItem(STORAGE_KEYS.preferredLanguage),
        ]);
        if (mounted && savedGuestCart) setGuestCartState(savedGuestCart);
        if (mounted && (savedLanguage === 'en' || savedLanguage === 'hi' || savedLanguage === 'te')) setPreferredLanguageState(savedLanguage);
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
      const session = active.current;
      if (!session || session.expiresAt <= Date.now()) {
        if (session) clearAccount(session, 'Your session ended. Sign in again.');
        throw new WorkspaceError('Sign in to continue.', 401);
      }
      try {
        const data = await workspaceRequest<T>(path, { ...options, token: session.token });
        if (active.current !== session) throw new WorkspaceError('Sign in to continue.', 401);
        // Detail writes can leave the still-mounted Studio, queue and catalog stale.
        if (session.role === 'seller' && options.method && options.method !== 'GET') {
          const resource = path.split('/')[2];
          const affected = resource === 'fulfillment' ? ['fulfillment', 'inventory', 'products', 'analytics', 'earnings']
            : resource === 'products' || resource === 'inventory' ? ['products', 'inventory'] : [];
          if (path.startsWith('/seller/') && affected.length) {
            void client.invalidateQueries({
              queryKey: ['workspace', session.generation],
              predicate: q => affected.includes(String(q.queryKey[2]).split('?')[0].slice('/seller/'.length))
                && String(q.queryKey[2]).startsWith('/seller/') && q.queryKey[2] !== path,
            });
          }
        }
        return data;
      } catch (error) {
        if (requiresSignIn(error)) clearAccount(session, 'Your session ended. Sign in again.');
        throw error;
      }
    },
    [clearAccount, client],
  );

  const requestRaw = useCallback(
    async <T = unknown,>(path: string, options: RequestOptions = {}) => {
      const session = active.current;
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
    [clearAccount],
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
      }).catch((error) => {
        if (session && requiresSignIn(error)) clearAccount(session, 'Your session ended. Sign in again.');
        throw error;
      });
      if (session !== active.current) throw new WorkspaceError('Session changed. Refresh your cart.', 401);
      if (!session && payload?.guest_token && payload.guest_token !== guestCartToken) {
        await setGuestCartToken(payload.guest_token);
      }
      return payload.data;
    },
    [clearAccount, guestCartToken, setGuestCartToken],
  );

  useEffect(() => {
    if (!account) return;
    const controller = new AbortController();
    let rotation = 0;
    let retry: ReturnType<typeof setTimeout> | undefined;
    const unsubscribe = subscribeTokenRefresh((token, platform) => {
      if (active.current !== account) return;
      const revision = ++rotation;
      const update = async (attempt: number) => {
        if (controller.signal.aborted || revision !== rotation || active.current !== account) return;
        try {
          await workspaceRequest('/push', {
            method: 'PATCH', token: account.token, signal: controller.signal,
            body: { token, platform },
          });
        } catch (error) {
          if (controller.signal.aborted || revision !== rotation || attempt >= 2 ||
              !(error instanceof WorkspaceError) || (error.status > 0 && error.status < 500)) return;
          retry = setTimeout(() => void update(attempt + 1), attempt ? 15000 : 3000);
        }
      };
      void update(0);
    });
    return () => {
      clearTimeout(retry);
      controller.abort();
      unsubscribe();
    };
  }, [account]);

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
      if (active.current !== session) return;
      const updated = { ...current, generation: session.generation };
      active.current = updated;
      setAccount(updated);
    } catch {
      // Transient offline errors handled by individual requests.
    }
  }, [clearAccount, request]);

  useEffect(() => {
    if (!account) return;
    const cancelExpiry = watchExpiry(account.expiresAt, () =>
      clearAccount(account, 'Your session ended. Sign in again.'));
    let pending = false;
    const listener = AppState.addEventListener('change', (state) => {
      if (state !== 'active' || pending || active.current !== account) return;
      pending = true;
      void refreshSession().finally(() => {
        pending = false;
      });
    });
    return () => {
      cancelExpiry();
      listener.remove();
    };
  }, [account, clearAccount, refreshSession]);

  return (
    <SessionContext.Provider
      value={{
        account,
        booting,
        sessionNotice,
        avatarVersion,
        bumpAvatarVersion,
        guestCartToken,
        setGuestCartToken,
        preferredLanguage,
        setPreferredLanguage,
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
