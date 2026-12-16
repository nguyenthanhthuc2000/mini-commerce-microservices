import { Link, useNavigate } from 'react-router';

import { useCreateProduct } from './hooks';
import { ProductForm } from './ProductForm';

export function NewProductPage() {
  const create = useCreateProduct();
  const navigate = useNavigate();
  return (
    <div className="stack">
      <Link to="/admin/products">All products</Link>
      <h1>New product</h1>
      <p className="muted">It is on sale right away. Add stock on the next page.</p>
      <ProductForm
        saving={create.isPending}
        error={create.error}
        onSubmit={(input) => {
          create.mutate(input, {
            onSuccess: (product) => {
              void navigate(`/admin/products/${product.id}`, { replace: true });
            },
          });
        }}
      />
    </div>
  );
}
