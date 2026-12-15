import type { CartItem } from '@/features/cart';
import { http } from '@/lib/http';
import type { Envelope, Order, Page } from '@/types/api';

export async function createOrder(input: { key: string; items: CartItem[] }): Promise<Order> {
  const { data } = await http.post<Envelope<Order>>(
    '/orders',
    { items: input.items },
    { headers: { 'Idempotency-Key': input.key } },
  );
  return data.data;
}

export async function fetchOrders(page: number, signal: AbortSignal): Promise<Page<Order>> {
  const { data } = await http.get<Page<Order>>('/orders', {
    signal,
    params: { page, per_page: 10 },
  });
  return data;
}

export async function fetchOrder(id: string, signal: AbortSignal): Promise<Order> {
  const { data } = await http.get<Envelope<Order>>(`/orders/${encodeURIComponent(id)}`, { signal });
  return data.data;
}

export async function cancelOrder(id: string): Promise<Order> {
  const { data } = await http.post<Envelope<Order>>(`/orders/${encodeURIComponent(id)}/cancel`);
  return data.data;
}
