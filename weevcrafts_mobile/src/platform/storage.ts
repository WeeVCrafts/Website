import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

const memoryFallback = new Map<string, string>();

export const STORAGE_KEYS = {
  sessionToken: 'weevcrafts.session.token',
  guestCartToken: 'weevcrafts.guest.cart',
} as const;

export async function getSecureItem(key: string): Promise<string | null> {
  if (Platform.OS === 'web') {
    try {
      return typeof sessionStorage !== 'undefined' ? sessionStorage.getItem(key) : memoryFallback.get(key) ?? null;
    } catch {
      return memoryFallback.get(key) ?? null;
    }
  }
  try {
    return await SecureStore.getItemAsync(key, {
      keychainAccessible: SecureStore.AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY,
    });
  } catch {
    return memoryFallback.get(key) ?? null;
  }
}

export async function setSecureItem(key: string, value: string): Promise<void> {
  memoryFallback.set(key, value);
  if (Platform.OS === 'web') {
    try {
      if (typeof sessionStorage !== 'undefined') sessionStorage.setItem(key, value);
    } catch {
      // Ignore storage quota errors in restricted web contexts.
    }
    return;
  }
  try {
    await SecureStore.setItemAsync(key, value, {
      keychainAccessible: SecureStore.AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY,
    });
  } catch {
    // Fallback remains in memory for the current session.
  }
}

export async function deleteSecureItem(key: string): Promise<void> {
  memoryFallback.delete(key);
  if (Platform.OS === 'web') {
    try {
      if (typeof sessionStorage !== 'undefined') sessionStorage.removeItem(key);
    } catch {
      // Ignore
    }
    return;
  }
  try {
    await SecureStore.deleteItemAsync(key);
  } catch {
    // Ignore
  }
}
