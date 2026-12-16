import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { refreshCatalog, stockKey } from '@/features/products';
import type { AdminOrder, Product } from '@/types/api';

import {
  adjustStock,
  type AdminOrderFilter,
  type AdminProductFilter,
  createProduct,
  fetchAdminOrder,
  fetchAdminOrders,
  fetchAdminProduct,
  fetchAdminProducts,
  type ProductInput,
  stopSelling,
  updateProduct,
} from './api';

const productsKey = ['admin', 'products'] as const;
const productKey = (id: number) => ['admin', 'product', id] as const;
const REFRESH_PENDING_MS = 3000;

export function useAdminProducts(filter: AdminProductFilter) {
  return useQuery({
    queryKey: [...productsKey, filter],
    queryFn: ({ signal }) => fetchAdminProducts(filter, signal),
    placeholderData: keepPreviousData,
  });
}

export function useAdminProduct(id: number) {
  return useQuery({
    queryKey: productKey(id),
    queryFn: ({ signal }) => fetchAdminProduct(id, signal),
  });
}

function useProductSaved() {
  const queryClient = useQueryClient();
  return (product: Product) => {
    queryClient.setQueryData(productKey(product.id), product);
    void queryClient.invalidateQueries({ queryKey: productsKey });
    refreshCatalog(queryClient);
  };
}

export function useCreateProduct() {
  return useMutation({ mutationFn: createProduct, onSuccess: useProductSaved() });
}

export function useUpdateProduct(id: number) {
  return useMutation({
    mutationFn: (input: ProductInput) => updateProduct(id, input),
    onSuccess: useProductSaved(),
  });
}

/** Takes a product off sale, or puts it back. */
export function useToggleSelling({ id, status, ...product }: Product) {
  return useMutation({
    mutationFn: () =>
      status === 'ACTIVE'
        ? stopSelling(id)
        : updateProduct(id, {
            category_id: product.category_id,
            name: product.name,
            description: product.description,
            price: product.price,
            status: 'ACTIVE',
          }),
    onSuccess: useProductSaved(),
  });
}

export function useAdjustStock(id: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { delta: number; reason: string }) => adjustStock(id, input),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: stockKey });
    },
  });
}

const pending = (order: AdminOrder) => order.status === 'PENDING';

/** Refreshes while an order on the page is still being processed. */
export function useAdminOrders(filter: AdminOrderFilter) {
  return useQuery({
    queryKey: ['admin', 'orders', filter],
    queryFn: ({ signal }) => fetchAdminOrders(filter, signal),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (q.state.data?.data.some(pending) ? REFRESH_PENDING_MS : false),
  });
}

export function useAdminOrder(id: string) {
  return useQuery({
    queryKey: ['admin', 'order', id],
    queryFn: ({ signal }) => fetchAdminOrder(id, signal),
    refetchInterval: (q) => (q.state.data && pending(q.state.data) ? REFRESH_PENDING_MS : false),
  });
}
