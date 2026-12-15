import type { OrderStatus } from '@/types/api';

interface Display {
  label: string;
  tone: string;
}

function display(status: OrderStatus): Display {
  switch (status) {
    case 'PENDING':
      return { label: 'Processing', tone: 'muted' };
    case 'CONFIRMED':
      return { label: 'Confirmed', tone: 'good' };
    case 'REJECTED':
      return { label: 'Rejected', tone: 'bad' };
    case 'CANCELLED':
      return { label: 'Cancelled', tone: 'muted' };
  }
}

export function StatusLabel({ status }: { status: OrderStatus }) {
  const { label, tone } = display(status);
  return <strong className={tone}>{label}</strong>;
}

const reasons: Record<string, string> = {
  INSUFFICIENT_STOCK: 'There is not enough stock for this order.',
  PRODUCT_NOT_FOUND: 'A product in this order has no stock yet.',
  TIMEOUT: 'The order took too long to process. Please order again.',
};

export function RejectReason({ reason }: { reason: string | null }) {
  return <p>{reasons[reason ?? ''] ?? 'The order could not be completed.'}</p>;
}
