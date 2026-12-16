import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import { useCart } from '@/features/cart';
import { stockKey } from '@/features/products';

import { cancelOrder, createOrder, fetchOrder, fetchOrders } from './api';

export const POLL_EVERY_MS = 1000;
export const POLL_FOR_MS = 30_000;

const orderKey = (id: string) => ['order', id] as const;
const ordersKey = ['orders'] as const;

/** Places the order for the current cart. Trying again after a failure reuses the key. */
export function useCheckout() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => {
      const cart = useCart.getState();
      return createOrder({ key: cart.ensureCheckoutKey(), items: cart.items });
    },
    onSuccess: (order) => {
      queryClient.setQueryData(orderKey(order.id), order);
      void queryClient.invalidateQueries({ queryKey: ordersKey });
    },
  });
}

export function useOrders(page: number) {
  return useQuery({
    queryKey: [...ordersKey, page],
    queryFn: ({ signal }) => fetchOrders(page, signal),
    placeholderData: keepPreviousData,
  });
}

/** Polls while the order is PENDING, for at most 30 seconds. */
export function useOrder(id: string) {
  const [polling, setPolling] = useState(true);
  const query = useQuery({
    queryKey: orderKey(id),
    queryFn: ({ signal }) => fetchOrder(id, signal),
    refetchInterval: (q) => (polling && q.state.data?.status === 'PENDING' ? POLL_EVERY_MS : false),
  });

  useEffect(() => {
    if (!polling) return undefined;
    const timer = setTimeout(() => {
      setPolling(false);
    }, POLL_FOR_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [polling]);

  return {
    order: query.data,
    isPending: query.isPending,
    error: query.error,
    stillProcessing: !polling && query.data?.status === 'PENDING',
    checkAgain: () => {
      setPolling(true);
      void query.refetch();
    },
  };
}

export function useCancelOrder(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => cancelOrder(id),
    onSuccess: (order) => {
      queryClient.setQueryData(orderKey(id), order);
    },
    onSettled: () => {
      // Also after a failure: the status may have changed in the meantime
      void queryClient.invalidateQueries({ queryKey: orderKey(id) });
      void queryClient.invalidateQueries({ queryKey: ordersKey });
      void queryClient.invalidateQueries({ queryKey: stockKey });
    },
  });
}
