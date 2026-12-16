import { http } from '@/lib/http';
import type { Category, Envelope, Page, Product, Stock } from '@/types/api';

export interface ProductFilter {
  search: string;
  categoryId: number | null;
  page: number;
}

export const PRODUCTS_PER_PAGE = 12;

export async function fetchProducts(
  filter: ProductFilter,
  signal: AbortSignal,
): Promise<Page<Product>> {
  const { data } = await http.get<Page<Product>>('/products', {
    signal,
    params: {
      page: filter.page,
      per_page: PRODUCTS_PER_PAGE,
      ...(filter.search !== '' && { search: filter.search }),
      ...(filter.categoryId !== null && { category_id: filter.categoryId }),
    },
  });
  return data;
}

export async function fetchProduct(id: number, signal: AbortSignal): Promise<Product> {
  const { data } = await http.get<Envelope<Product>>(`/products/${id}`, { signal });
  return data.data;
}

export async function fetchCategories(signal: AbortSignal): Promise<Category[]> {
  const { data } = await http.get<Envelope<Category[]>>('/categories', { signal });
  return data.data;
}

export async function fetchStocks(ids: number[], signal: AbortSignal): Promise<Stock[]> {
  const { data } = await http.get<Envelope<Stock[]>>('/inventory/stocks', {
    signal,
    params: { product_ids: ids.join(',') },
  });
  return data.data;
}
