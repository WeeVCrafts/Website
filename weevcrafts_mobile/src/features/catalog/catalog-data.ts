import { useInfiniteQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { getCatalogPage, type Sort } from '@/api/catalog';
import { getSecureItem, setSecureItem, STORAGE_KEYS } from '@/platform/storage';

export type PreferredCountry = 'IN' | 'US';

export function usePreferredCountry(): [PreferredCountry, (country: PreferredCountry) => void] {
  const [country, setCountry] = useState<PreferredCountry>('IN');
  useEffect(() => {
    let active = true;
    void getSecureItem(STORAGE_KEYS.preferredCountry).then((value) => {
      if (active && (value === 'IN' || value === 'US')) setCountry(value);
    });
    return () => { active = false; };
  }, []);
  const update = (next: PreferredCountry) => {
    setCountry(next);
    void setSecureItem(STORAGE_KEYS.preferredCountry, next);
  };
  return [country, update];
}

export function useCatalog(query: string, sort?: Sort, category?: string, price?: string, stocked?: boolean, countryCode?: 'IN' | 'US') {
  return useInfiniteQuery({
    queryKey: ['catalog', query, sort, category, price, stocked, countryCode],
    queryFn: ({ pageParam, signal }) => getCatalogPage(query, sort, pageParam, signal, category, price, stocked, countryCode),
    initialPageParam: 0,
    getNextPageParam: (page) => page.nextOffset,
    staleTime: 30_000,
    gcTime: 5 * 60_000,
  });
}
