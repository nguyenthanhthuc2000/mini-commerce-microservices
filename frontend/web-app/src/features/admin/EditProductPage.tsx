import { Link, useParams } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import type { Product } from '@/types/api';

import { useAdminProduct, useToggleSelling, useUpdateProduct } from './hooks';
import { ProductForm } from './ProductForm';
import { SellingLabel } from './SellingLabel';
import { StockForm } from './StockForm';

export function EditProductPage() {
  const product = useAdminProduct(Number(useParams().id));
  if (product.isPending) return <Loading />;
  if (!product.data)
    return <ErrorMessage error={product.error} onRetry={() => void product.refetch()} />;
  return <EditProduct key={product.data.id} product={product.data} />;
}

function EditProduct({ product }: { product: Product }) {
  const save = useUpdateProduct(product.id);
  const toggle = useToggleSelling(product);
  const onSale = product.status === 'ACTIVE';

  return (
    <div className="stack">
      <Link to="/admin/products">All products</Link>
      <h1>{product.name}</h1>
      <div className="edit-product">
        <section className="stack" aria-label="Details">
          <ProductForm
            product={product}
            saving={save.isPending}
            error={save.error}
            onSubmit={({ category_id, name, description, price }) => {
              save.mutate({ category_id, name, description, price });
            }}
          />
          {save.isSuccess && (
            <p role="status" className="notice">
              Saved. Orders that already exist keep their price.
            </p>
          )}
        </section>
        <div className="stack">
          <section className="panel" aria-labelledby="selling">
            <h2 id="selling">Selling</h2>
            <SellingLabel status={product.status} />
            <p className="muted">
              {onSale
                ? 'Customers can find and order this product.'
                : 'Customers cannot see this product. Existing orders are not affected.'}
            </p>
            {toggle.isError && <ErrorMessage error={toggle.error} />}
            <button
              type="button"
              className={onSale ? 'danger' : ''}
              disabled={toggle.isPending}
              onClick={() => {
                toggle.mutate();
              }}
            >
              {onSale ? 'Stop selling' : 'Sell again'}
            </button>
          </section>
          <StockForm productId={product.id} />
        </div>
      </div>
    </div>
  );
}
