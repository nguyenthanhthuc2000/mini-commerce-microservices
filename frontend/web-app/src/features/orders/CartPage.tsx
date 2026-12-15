import { useQueries } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { useAuth } from '@/features/auth';
import { cartTotal, MAX_QUANTITY, useCart } from '@/features/cart';
import { productQuery } from '@/features/products';
import { formatMoney } from '@/lib/format';

import { useCheckout } from './hooks';

export function CartPage() {
  const { items, setQuantity, remove, clear } = useCart();
  const signedIn = useAuth((state) => state.token !== null);
  const navigate = useNavigate();
  const checkout = useCheckout();
  const products = useQueries({ queries: items.map((item) => productQuery(item.product_id)) });

  if (items.length === 0) {
    return (
      <>
        <h1>Cart</h1>
        <p>
          Your cart is empty. <Link to="/">Browse products</Link>
        </p>
      </>
    );
  }

  const prices = new Map(
    products.flatMap((query) => (query.data ? [[query.data.id, query.data.price]] : [])),
  );
  const total = cartTotal(items, prices);
  const placeOrder = () => {
    checkout.mutate(undefined, {
      onSuccess: (order) => {
        clear();
        void navigate(`/orders/${order.id}`);
      },
    });
  };

  return (
    <>
      <h1>Cart</h1>
      <ul className="lines">
        {items.map((item, index) => {
          const query = products[index];
          const name = query?.data?.name ?? `Product ${item.product_id}`;
          return (
            <li key={item.product_id} className="card line">
              <Link to={`/products/${item.product_id}`}>{name}</Link>
              <span>{query?.data && formatMoney(query.data.price)}</span>
              {query?.isError && (
                <ErrorMessage error={query.error} onRetry={() => void query.refetch()} />
              )}
              <label>
                Quantity
                <input
                  type="number"
                  min={1}
                  max={MAX_QUANTITY}
                  value={item.quantity}
                  disabled={checkout.isPending}
                  onChange={(e) => {
                    setQuantity(item.product_id, e.target.valueAsNumber);
                  }}
                />
              </label>
              <button
                type="button"
                disabled={checkout.isPending}
                aria-label={`Remove ${name}`}
                onClick={() => {
                  remove(item.product_id);
                }}
              >
                Remove
              </button>
            </li>
          );
        })}
      </ul>
      <p className="price">Total: {total === null ? '…' : formatMoney(total)}</p>
      <p className="muted">Cash on delivery. Prices are confirmed when you place the order.</p>
      {checkout.isError && <ErrorMessage error={checkout.error} />}
      {signedIn ? (
        <button
          type="button"
          className="primary"
          disabled={checkout.isPending || total === null}
          onClick={placeOrder}
        >
          {checkout.isPending ? 'Placing order…' : 'Place order'}
        </button>
      ) : (
        <Link to="/login" state={{ from: '/cart' }}>
          Log in to place the order
        </Link>
      )}
    </>
  );
}
