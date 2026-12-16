import { type QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Link, Navigate, Route, Routes } from 'react-router';

import {
  AdminLayout,
  AdminOrderPage,
  AdminOrdersPage,
  AdminProductsPage,
  EditProductPage,
  NewProductPage,
} from '@/features/admin';
import { GuestOnly, LoginPage, RegisterPage, RequireAdmin, RequireAuth } from '@/features/auth';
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
            <Route path="admin" element={<RequireAdmin />}>
              <Route element={<AdminLayout />}>
                <Route index element={<Navigate to="products" replace />} />
                <Route path="products" element={<AdminProductsPage />} />
                <Route path="products/new" element={<NewProductPage />} />
                <Route path="products/:id" element={<EditProductPage />} />
                <Route path="orders" element={<AdminOrdersPage />} />
                <Route path="orders/:id" element={<AdminOrderPage />} />
              </Route>
            </Route>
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
