import type { OrderStatus } from '@/types/api';

interface Display {
  label: string;
  tone: string;
}

export function statusDisplay(status: OrderStatus): Display {
  switch (status) {
    case 'PENDING':
      return { label: 'Processing', tone: 'warn' };
    case 'CONFIRMED':
      return { label: 'Confirmed', tone: 'good' };
    case 'REJECTED':
      return { label: 'Rejected', tone: 'bad' };
    case 'CANCELLED':
      return { label: 'Cancelled', tone: 'muted' };
  }
}
