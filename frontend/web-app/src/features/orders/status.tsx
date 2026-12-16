import type { Order, OrderStatus } from '@/types/api';

import { statusDisplay } from './statusDisplay';

export function StatusLabel({ status }: { status: OrderStatus }) {
  const { label, tone } = statusDisplay(status);
  return <strong className={`pill ${tone}`}>{label}</strong>;
}

const reasons: Record<string, string> = {
  INSUFFICIENT_STOCK: 'There is not enough stock for this order.',
  PRODUCT_NOT_FOUND: 'A product in this order has no stock yet.',
  TIMEOUT: 'The order took too long to process. Please order again.',
};

function describe(order: Order): string {
  switch (order.status) {
    case 'PENDING':
      return 'Checking stock, this takes a moment…';
    case 'CONFIRMED':
      return 'Your items are reserved. Pay in cash when they arrive.';
    case 'REJECTED':
      return reasons[order.reject_reason ?? ''] ?? 'The order could not be completed.';
    case 'CANCELLED':
      return 'This order was cancelled. There is nothing to pay.';
  }
}

export function StatusText({ order }: { order: Order }) {
  return <p>{describe(order)}</p>;
}
