import type { ProductStatus } from '@/types/api';

export function SellingLabel({ status }: { status: ProductStatus }) {
  return status === 'ACTIVE' ? (
    <strong className="pill good">On sale</strong>
  ) : (
    <strong className="pill muted">Not sold</strong>
  );
}
