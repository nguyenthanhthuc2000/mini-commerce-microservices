import { http } from '@/lib/http';
import type {
  AdminOrder,
  Envelope,
  OrderStatus,
  Page,
  Product,
  ProductStatus,
  Stock,
} from '@/types/api';

const PER_PAGE = 20;

export interface AdminProductFilter {
  search: string;
  status: ProductStatus | null;
  page: number;
}

export interface AdminOrderFilter {
  status: OrderStatus | null;
  page: number;
}

/** What an admin can change about a product. The sku is fixed once it exists. */
export interface ProductInput {
  category_id: number;
  name: string;
  description: string | null;
  price: number;
}

export async function fetchAdminProducts(
  filter: AdminProductFilter,
  signal: AbortSignal,
): Promise<Page<Product>> {
  const { data } = await http.get<Page<Product>>('/admin/products', {
    signal,
    params: {
      page: filter.page,
      per_page: PER_PAGE,
      ...(filter.search !== '' && { search: filter.search }),
      ...(filter.status !== null && { status: filter.status }),
    },
  });
  return data;
}

export async function fetchAdminProduct(id: number, signal: AbortSignal): Promise<Product> {
  const { data } = await http.get<Envelope<Product>>(`/admin/products/${id}`, { signal });
  return data.data;
}

export async function createProduct(input: ProductInput & { sku: string }): Promise<Product> {
  const { data } = await http.post<Envelope<Product>>('/products', input);
  return data.data;
}

export async function updateProduct(
  id: number,
  input: ProductInput & { status?: ProductStatus },
): Promise<Product> {
  const { data } = await http.put<Envelope<Product>>(`/products/${id}`, input);
  return data.data;
}

export async function stopSelling(id: number): Promise<Product> {
  const { data } = await http.delete<Envelope<Product>>(`/products/${id}`);
  return data.data;
}

export async function adjustStock(
  id: number,
  input: { delta: number; reason: string },
): Promise<Stock & { reserved_quantity: number }> {
  const { data } = await http.post<Envelope<Stock & { reserved_quantity: number }>>(
    `/inventory/stocks/${id}/adjustments`,
    input,
  );
  return data.data;
}

export async function fetchAdminOrders(
  filter: AdminOrderFilter,
  signal: AbortSignal,
): Promise<Page<AdminOrder>> {
  const { data } = await http.get<Page<AdminOrder>>('/admin/orders', {
    signal,
    params: {
      page: filter.page,
      per_page: PER_PAGE,
      ...(filter.status !== null && { status: filter.status }),
    },
  });
  return data;
}

export async function fetchAdminOrder(id: string, signal: AbortSignal): Promise<AdminOrder> {
  const { data } = await http.get<Envelope<AdminOrder>>(`/admin/orders/${encodeURIComponent(id)}`, {
    signal,
  });
  return data.data;
}
