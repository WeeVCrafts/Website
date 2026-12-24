import { useInfiniteQuery } from '@tanstack/react-query';
import { getCatalogPage, type Sort } from '@/api/catalog';

export function useCatalog(query: string, sort?: Sort, category?: string, price?: string, stocked?: boolean) {
  return useInfiniteQuery({
    queryKey: ['catalog', query, sort, category, price, stocked],
    queryFn: ({ pageParam, signal }) => getCatalogPage(query, sort, pageParam, signal, category, price, stocked),
    initialPageParam: 0,
    getNextPageParam: (page) => page.nextOffset,
    staleTime: 30_000,
    gcTime: 5 * 60_000,
  });
}
