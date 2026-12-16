import { keepPreviousData, type QueryClient, queryOptions, useQuery } from '@tanstack/react-query';

import {
  fetchCategories,
  fetchProduct,
  fetchProducts,
  fetchStocks,
  type ProductFilter,
} from './api';

export const stockKey = ['stocks'] as const;
const productsKey = ['products'] as const;
const productKey = ['product'] as const;

export const productQuery = (id: number) =>
  queryOptions({
    queryKey: [...productKey, id],
    queryFn: ({ signal }) => fetchProduct(id, signal),
    staleTime: 30_000,
  });

export function useProducts(filter: ProductFilter) {
  return useQuery({
    queryKey: [...productsKey, filter],
    queryFn: ({ signal }) => fetchProducts(filter, signal),
    placeholderData: keepPreviousData,
  });
}

/** Call after a product changed. */
export function refreshCatalog(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: productsKey });
  void queryClient.invalidateQueries({ queryKey: productKey });
}

export function useCategories() {
  return useQuery({
    queryKey: ['categories'],
    queryFn: ({ signal }) => fetchCategories(signal),
    staleTime: 5 * 60_000,
  });
}

export function useStocks(ids: number[]) {
  return useQuery({
    queryKey: [...stockKey, ids],
    queryFn: ({ signal }) => fetchStocks(ids, signal),
    enabled: ids.length > 0,
    select: (stocks) =>
      new Map(stocks.map((stock) => [stock.product_id, stock.available_quantity])),
  });
}
