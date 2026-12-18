import { useInfiniteQuery } from '@tanstack/react-query';
import { getCatalogPage, type Sort } from '@/api/catalog';

export function useCatalog(query: string, sort?: Sort, category?: string) {
  return useInfiniteQuery({
    queryKey: ['catalog', query, sort, category],
    queryFn: ({ pageParam, signal }) => getCatalogPage(query, sort, pageParam, signal, category),
    initialPageParam: 0,
    getNextPageParam: (page) => page.nextOffset,
  });
}
