import { render } from '@testing-library/react';
import { MemoryRouter } from 'react-router';

import { App } from '@/app/App';
import { createQueryClient } from '@/app/queryClient';
import { useAuth } from '@/features/auth';
import type { Order, Product, User } from '@/types/api';

export const user: User = { id: 7, name: 'Demo User', email: 'user@example.com', role: 'USER' };
export const session = { access_token: 'token-1', token_type: 'Bearer', expires_in: 3600, user };

export const product: Product = {
  id: 101,
  category_id: 1,
  sku: 'IPHONE',
  name: 'iPhone 16',
  description: 'Demo',
  price: 20_000_000,
  status: 'ACTIVE',
};

export const order: Order = {
  id: 'order-1',
  order_code: 'ORD-20261216-000001',
  status: 'PENDING',
  reject_reason: null,
  total_amount: 40_000_000,
  items: [
    {
      product_id: 101,
      product_name: 'iPhone 16',
      unit_price: 20_000_000,
      quantity: 2,
      subtotal: 40_000_000,
    },
  ],
  created_at: '2026-12-16T10:00:00Z',
};

export const signIn = () => {
  useAuth.getState().signIn(session.access_token, user);
};

export const signInAsAdmin = () => {
  useAuth.getState().signIn('admin-token', { ...user, id: 1, name: 'Admin', role: 'ADMIN' });
};

export const failure = (code: string) => ({ error: { code, message: code, details: {} } });

/** The real application, with only the network replaced. */
export function renderApp(path: string) {
  const queryClient = createQueryClient();
  queryClient.setDefaultOptions({ queries: { retry: false } });
  return render(
    <MemoryRouter initialEntries={[path]}>
      <App queryClient={queryClient} />
    </MemoryRouter>,
  );
}
