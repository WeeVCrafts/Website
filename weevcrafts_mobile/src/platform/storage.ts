import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

const memoryFallback = new Map<string, string>();

export const STORAGE_KEYS = {
  sessionToken: 'weevcrafts.session.token',
  guestCartToken: 'weevcrafts.guest.cart',
  preferredLanguage: 'weevcrafts.preferred.language',
  preferredCountry: 'weevcrafts.preferred.country',
  recentlyViewed: 'weevcrafts.recently.viewed',
  compareProducts: 'weevcrafts.compare.products',
} as const;

export type GrowthProductSnapshot = {
  id: number;
  slug: string;
  name: string;
  image_url: string;
  price_cents: number;
  compare_at_cents?: number;
  brand?: string;
  category_name?: string;
  available?: number;
  rating?: number;
};

function scopedKey(key: string, scope: string): string {
  return `${key}:${scope || 'guest'}`;
}

async function getJSON<T>(key: string): Promise<T | null> {
  const raw = await getSecureItem(key);
  if (!raw) return null;
  try {
    return JSON.parse(raw) as T;
  } catch {
    await deleteSecureItem(key);
    return null;
  }
}

export async function getGrowthProducts(key: string, scope: string): Promise<GrowthProductSnapshot[]> {
  const value = await getJSON<unknown>(scopedKey(key, scope));
  return Array.isArray(value) ? value.filter((item): item is GrowthProductSnapshot => !!item && typeof item === 'object' && typeof (item as GrowthProductSnapshot).slug === 'string') : [];
}

export async function setGrowthProducts(key: string, scope: string, products: GrowthProductSnapshot[]): Promise<void> {
  await setSecureItem(scopedKey(key, scope), JSON.stringify(products.slice(0, 8)));
}

export async function clearGrowthHistory(scope: string): Promise<void> {
  await Promise.all([
    deleteSecureItem(scopedKey(STORAGE_KEYS.recentlyViewed, scope)),
    deleteSecureItem(scopedKey(STORAGE_KEYS.compareProducts, scope)),
  ]);
}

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
