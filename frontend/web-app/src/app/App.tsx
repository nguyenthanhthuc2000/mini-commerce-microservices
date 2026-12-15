import { type QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Link, Route, Routes } from 'react-router';

import { GuestOnly, LoginPage, RegisterPage, RequireAuth } from '@/features/auth';
import { CartPage, OrderPage, OrdersPage } from '@/features/orders';
import { ProductPage, ProductsPage } from '@/features/products';

import { Layout } from './Layout';

export function App({ queryClient }: { queryClient: QueryClient }) {
  return (
    <QueryClientProvider client={queryClient}>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<ProductsPage />} />
          <Route path="products/:id" element={<ProductPage />} />
          <Route path="cart" element={<CartPage />} />
          <Route element={<GuestOnly />}>
            <Route path="login" element={<LoginPage />} />
            <Route path="register" element={<RegisterPage />} />
          </Route>
          <Route element={<RequireAuth />}>
            <Route path="orders" element={<OrdersPage />} />
            <Route path="orders/:id" element={<OrderPage />} />
          </Route>
          <Route
            path="*"
            element={
              <p>
                Page not found. <Link to="/">Back to products</Link>
              </p>
            }
          />
        </Route>
      </Routes>
    </QueryClientProvider>
  );
}
