import { useParams } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { formatDateTime, formatMoney } from '@/lib/format';

import { useCancelOrder, useOrder } from './hooks';
import { RejectReason, StatusLabel } from './status';

export function OrderPage() {
  const id = useParams().id ?? '';
  return <OrderDetail key={id} id={id} />; // a new order starts a new polling period
}

function OrderDetail({ id }: { id: string }) {
  const query = useOrder(id);
  const cancel = useCancelOrder(id);

  if (query.isPending) return <Loading />;
  if (!query.order) return <ErrorMessage error={query.error} onRetry={query.checkAgain} />;

  const { order } = query;
  return (
    <article className="card">
      <h1>Order {order.order_code}</h1>
      <p aria-live="polite">
        Status: <StatusLabel status={order.status} />
      </p>
      {order.status === 'PENDING' && !query.stillProcessing && (
        <Loading label="Checking stock, this takes a moment…" />
      )}
      {query.stillProcessing && (
        <p>
          Your order is still processing.{' '}
          <button type="button" onClick={query.checkAgain}>
            Check again
          </button>
        </p>
      )}
      {order.status === 'REJECTED' && <RejectReason reason={order.reject_reason} />}
      <table>
        <thead>
          <tr>
            <th scope="col">Product</th>
            <th scope="col">Price</th>
            <th scope="col">Quantity</th>
            <th scope="col">Subtotal</th>
          </tr>
        </thead>
        <tbody>
          {order.items.map((item) => (
            <tr key={item.product_id}>
              <td>{item.product_name}</td>
              <td>{formatMoney(item.unit_price)}</td>
              <td>{item.quantity}</td>
              <td>{formatMoney(item.subtotal)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="price">Total: {formatMoney(order.total_amount)}</p>
      <p className="muted">Placed {formatDateTime(order.created_at)}, cash on delivery</p>
      {cancel.isError && <ErrorMessage error={cancel.error} />}
      {(order.status === 'PENDING' || order.status === 'CONFIRMED') && (
        <button
          type="button"
          disabled={cancel.isPending}
          onClick={() => {
            cancel.mutate();
          }}
        >
          {cancel.isPending ? 'Cancelling…' : 'Cancel order'}
        </button>
      )}
    </article>
  );
}
