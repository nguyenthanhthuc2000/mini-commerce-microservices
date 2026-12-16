import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useParams } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { QuantityField } from '@/components/QuantityField';
import { MAX_QUANTITY, useCart } from '@/features/cart';
import { formatMoney } from '@/lib/format';

import { productQuery, useStocks } from './hooks';
import { ProductArt } from './ProductArt';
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
    <article className="detail">
      <div className="tile">
        <ProductArt categoryId={product.data.category_id} />
      </div>
      <div className="stack">
        <Link to="/">All products</Link>
        <h1>{product.data.name}</h1>
        <p className="price price-large">{formatMoney(product.data.price)}</p>
        <StockLabel available={available} failed={stocks.isError} />
        {product.data.description !== null && <p>{product.data.description}</p>}
        <form
          className="buy"
          onSubmit={(event) => {
            event.preventDefault();
            setResult(add(id, quantity) ? 'added' : 'full');
          }}
        >
          <QuantityField
            label="Quantity"
            value={quantity}
            max={MAX_QUANTITY}
            onChange={setQuantity}
          />
          <button type="submit" className="primary" disabled={available === 0}>
            Add to cart
          </button>
        </form>
        {result === 'added' && (
          <p role="status" className="notice">
            Added. <Link to="/cart">Go to cart</Link>
          </p>
        )}
        {result === 'full' && (
          <p role="alert">Your cart already holds the maximum number of different products.</p>
        )}
      </div>
    </article>
  );
}
