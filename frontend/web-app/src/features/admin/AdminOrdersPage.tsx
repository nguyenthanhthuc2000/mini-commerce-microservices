import { Link } from 'react-router';

import { EmptyState } from '@/components/EmptyState';
import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { Pagination } from '@/components/Pagination';
import { statusDisplay, StatusLabel } from '@/features/orders';
import { formatDateTime, formatMoney, formatNumber } from '@/lib/format';
import { useUrlFilters } from '@/lib/urlFilters';
import type { OrderStatus } from '@/types/api';

import { useAdminOrders } from './hooks';
import { rejectReason } from './reasons';
import { StatusFilter } from './StatusFilter';

const values: OrderStatus[] = ['PENDING', 'CONFIRMED', 'REJECTED', 'CANCELLED'];
const statuses = values.map((value) => ({ value, label: statusDisplay(value).label }));

export function AdminOrdersPage() {
  const { params, page, update } = useUrlFilters();
  const status = values.find((value) => value === params.get('status')) ?? null;
  const orders = useAdminOrders({ status, page });
  const items = orders.data?.data ?? [];

  return (
    <>
      <div className="toolbar">
        <h1>Orders</h1>
        {orders.data && (
          <p className="muted">
            {formatNumber(orders.data.meta.total)}{' '}
            {orders.data.meta.total === 1 ? 'order' : 'orders'}
          </p>
        )}
      </div>
      <div className="toolbar">
        <StatusFilter
          options={statuses}
          value={status}
          onChange={(value) => {
            update({ status: value ?? '' });
          }}
        />
      </div>

      {orders.isPending && <Loading />}
      {orders.isError && (
        <ErrorMessage error={orders.error} onRetry={() => void orders.refetch()} />
      )}
      {orders.isSuccess && items.length === 0 && <EmptyState title="No orders found." />}
      {items.length > 0 && (
        <div className="table-scroll" aria-busy={orders.isPlaceholderData}>
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">Order</th>
                <th scope="col">Customer</th>
                <th scope="col">Status</th>
                <th scope="col" className="number">
                  Total
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((order) => (
                <tr key={order.id}>
                  <td>
                    <Link to={`/admin/orders/${order.id}`}>{order.order_code}</Link>
                    <span className="muted">{formatDateTime(order.created_at)}</span>
                  </td>
                  <td className="customer">#{order.user_id}</td>
                  <td>
                    <StatusLabel status={order.status} />
                    <span className="muted">{rejectReason(order.reject_reason)}</span>
                  </td>
                  <td className="number">{formatMoney(order.total_amount)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {orders.data && (
        <Pagination
          page={orders.data.meta.page}
          perPage={orders.data.meta.per_page}
          total={orders.data.meta.total}
          onChange={(next) => {
            update({ page: String(next) });
          }}
        />
      )}
    </>
  );
}
