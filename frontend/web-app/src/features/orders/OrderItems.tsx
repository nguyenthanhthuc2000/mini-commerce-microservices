import { formatMoney } from '@/lib/format';
import type { Order } from '@/types/api';

export function OrderItems({ order }: { order: Order }) {
  return (
    <>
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
    </>
  );
}
