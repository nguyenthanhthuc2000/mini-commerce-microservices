import { useState } from 'react';
import { Link } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { Pagination } from '@/components/Pagination';
import { formatDateTime, formatMoney } from '@/lib/format';

import { useOrders } from './hooks';
import { StatusLabel } from './status';

export function OrdersPage() {
  const [page, setPage] = useState(1);
  const orders = useOrders(page);

  return (
    <>
      <h1>My orders</h1>
      {orders.isPending && <Loading />}
      {orders.isError && (
        <ErrorMessage error={orders.error} onRetry={() => void orders.refetch()} />
      )}
      {orders.data?.data.length === 0 && <p>You have no orders yet.</p>}
      <ul className="lines">
        {orders.data?.data.map((order) => (
          <li key={order.id} className="card line">
            <Link to={`/orders/${order.id}`}>{order.order_code}</Link>
            <span>{formatDateTime(order.created_at)}</span>
            <span>{formatMoney(order.total_amount)}</span>
            <StatusLabel status={order.status} />
          </li>
        ))}
      </ul>
      {orders.data && (
        <Pagination
          page={page}
          perPage={orders.data.meta.per_page}
          total={orders.data.meta.total}
          onChange={setPage}
        />
      )}
    </>
  );
}
