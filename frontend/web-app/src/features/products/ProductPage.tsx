import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useParams } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { MAX_QUANTITY, useCart } from '@/features/cart';
import { formatMoney } from '@/lib/format';

import { productQuery, useStocks } from './hooks';
import { StockLabel } from './StockLabel';

export function ProductPage() {
  const id = Number(useParams().id);
  const product = useQuery(productQuery(id));
  const stocks = useStocks([id]);
  const add = useCart((state) => state.add);
  const [quantity, setQuantity] = useState(1);
  const [result, setResult] = useState<'added' | 'full' | null>(null);

  if (product.isPending) return <Loading />;
  if (product.isError)
    return <ErrorMessage error={product.error} onRetry={() => void product.refetch()} />;

  const available = stocks.data?.get(id);
  return (
    <article className="card">
      <h1>{product.data.name}</h1>
      <p className="price">{formatMoney(product.data.price)}</p>
      <StockLabel available={available} failed={stocks.isError} />
      {product.data.description !== null && <p>{product.data.description}</p>}
      <form
        className="filters"
        onSubmit={(event) => {
          event.preventDefault();
          setResult(add(id, quantity) ? 'added' : 'full');
        }}
      >
        <label>
          Quantity
          <input
            type="number"
            required
            min={1}
            max={MAX_QUANTITY}
            value={quantity}
            onChange={(e) => {
              setQuantity(e.target.valueAsNumber || 1);
            }}
          />
        </label>
        <button type="submit" className="primary" disabled={available === 0}>
          Add to cart
        </button>
      </form>
      {result === 'added' && (
        <p role="status">
          Added. <Link to="/cart">Go to cart</Link>
        </p>
      )}
      {result === 'full' && (
        <p role="alert">Your cart already holds the maximum number of different products.</p>
      )}
    </article>
  );
}
