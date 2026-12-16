import { Link, useParams } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { OrderItems, StatusLabel } from '@/features/orders';
import { formatDateTime } from '@/lib/format';

import { useAdminOrder } from './hooks';
import { rejectReason } from './reasons';

export function AdminOrderPage() {
  const query = useAdminOrder(useParams().id ?? '');
  if (query.isPending) return <Loading />;
  if (!query.data) return <ErrorMessage error={query.error} onRetry={() => void query.refetch()} />;

  const order = query.data;
  return (
    <article className="stack order">
      <Link to="/admin/orders">All orders</Link>
      <div>
        <h1>Order {order.order_code}</h1>
        <p className="muted">
          Customer #{order.user_id}, placed {formatDateTime(order.created_at)}
        </p>
      </div>
      <div className={`status-panel ${order.status.toLowerCase()}`} aria-live="polite">
        <StatusLabel status={order.status} />
        {order.reject_reason !== null && <p>{rejectReason(order.reject_reason)}</p>}
      </div>
      <OrderItems order={order} />
    </article>
  );
}
