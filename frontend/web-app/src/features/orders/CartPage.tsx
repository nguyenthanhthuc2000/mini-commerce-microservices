import { useQueries } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router';

import { EmptyState } from '@/components/EmptyState';
import { ErrorMessage } from '@/components/ErrorMessage';
import { QuantityField } from '@/components/QuantityField';
import { useAuth } from '@/features/auth';
import { cartTotal, MAX_QUANTITY, useCart } from '@/features/cart';
import { ProductArt, productQuery } from '@/features/products';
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
        <EmptyState title="Your cart is empty.">
          <Link className="button primary" to="/">
            Browse products
          </Link>
        </EmptyState>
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
      <div className="cart">
        <ul className="lines">
          {items.map((item, index) => {
            const query = products[index];
            const name = query?.data?.name ?? `Product ${item.product_id}`;
            return (
              <li key={item.product_id} className="cart-line">
                <div className="tile">
                  <ProductArt categoryId={query?.data?.category_id} />
                </div>
                <div className="cart-name">
                  <Link to={`/products/${item.product_id}`}>{name}</Link>
                  {query?.data && (
                    <span className="muted">{formatMoney(query.data.price)} each</span>
                  )}
                  {query?.isError && (
                    <ErrorMessage error={query.error} onRetry={() => void query.refetch()} />
                  )}
                </div>
                <QuantityField
                  label={`Quantity of ${name}`}
                  value={item.quantity}
                  max={MAX_QUANTITY}
                  disabled={checkout.isPending}
                  onChange={(quantity) => {
                    setQuantity(item.product_id, quantity);
                  }}
                />
                <span className="cart-subtotal">
                  {query?.data && formatMoney(query.data.price * item.quantity)}
                </span>
                <button
                  type="button"
                  className="link-button"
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
        <section className="summary" aria-label="Order summary">
          <p className="total">
            <span>Total</span>
            <strong>{total === null ? '…' : formatMoney(total)}</strong>
          </p>
          <p className="muted">
            Pay in cash on delivery. Prices are confirmed when you place the order.
          </p>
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
            <Link className="button primary" to="/login" state={{ from: '/cart' }}>
              Log in to place the order
            </Link>
          )}
        </section>
      </div>
    </>
  );
}
