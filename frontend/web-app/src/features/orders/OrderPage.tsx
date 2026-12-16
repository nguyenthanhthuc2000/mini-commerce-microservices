import { Link, useParams } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { formatDateTime, formatMoney } from '@/lib/format';

import { useCancelOrder, useOrder } from './hooks';
import { StatusLabel, StatusText } from './status';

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
    <article className="stack order">
      <Link to="/orders">My orders</Link>
      <div>
        <h1>Order {order.order_code}</h1>
        <p className="muted">Placed {formatDateTime(order.created_at)}</p>
      </div>
      <div className={`status-panel ${order.status.toLowerCase()}`} aria-live="polite">
        <StatusLabel status={order.status} />
        {query.stillProcessing ? (
          <>
            <p>Your order is still processing.</p>
            <button type="button" onClick={query.checkAgain}>
              Check again
            </button>
          </>
        ) : (
          <StatusText order={order} />
        )}
      </div>
      <div className="table-scroll">
        <table>
          <thead>
            <tr>
              <th scope="col">Product</th>
              <th scope="col" className="number unit-price">
                Price
              </th>
              <th scope="col" className="number">
                Quantity
              </th>
              <th scope="col" className="number">
                Subtotal
              </th>
            </tr>
          </thead>
          <tbody>
            {order.items.map((item) => (
              <tr key={item.product_id}>
                <td>{item.product_name}</td>
                <td className="number unit-price">{formatMoney(item.unit_price)}</td>
                <td className="number">{item.quantity}</td>
                <td className="number">{formatMoney(item.subtotal)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="total">
        <span>Total, cash on delivery</span>
        <strong>{formatMoney(order.total_amount)}</strong>
      </p>
      {cancel.isError && <ErrorMessage error={cancel.error} />}
      {(order.status === 'PENDING' || order.status === 'CONFIRMED') && (
        <button
          type="button"
          className="danger"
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
