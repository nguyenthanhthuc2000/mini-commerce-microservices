import { type SubmitEvent, useState } from 'react';

import { ErrorMessage } from '@/components/ErrorMessage';
import { useCategories } from '@/features/products';
import type { Product } from '@/types/api';

import type { ProductInput } from './api';

const MAX_PRICE = 1_000_000_000_000;

interface Props {
  product?: Product;
  saving: boolean;
  error: unknown;
  onSubmit: (input: ProductInput & { sku: string }) => void;
}

export function ProductForm({ product, saving, error, onSubmit }: Props) {
  const categories = useCategories();
  const [sku, setSku] = useState(product?.sku ?? '');
  const [name, setName] = useState(product?.name ?? '');
  const [categoryId, setCategoryId] = useState(product ? String(product.category_id) : '');
  const [price, setPrice] = useState(product ? String(product.price) : '');
  const [description, setDescription] = useState(product?.description ?? '');

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    onSubmit({
      sku: sku.trim(),
      name: name.trim(),
      category_id: Number(categoryId),
      price: Number(price),
      description: description.trim() || null,
    });
  };

  return (
    <form className="form" onSubmit={submit}>
      <label>
        Name
        <input
          required
          maxLength={255}
          value={name}
          onChange={(e) => {
            setName(e.target.value);
          }}
        />
      </label>
      <label>
        {product ? 'SKU (cannot be changed)' : 'SKU (cannot be changed later)'}
        <input
          required
          maxLength={50}
          disabled={product !== undefined}
          value={sku}
          onChange={(e) => {
            setSku(e.target.value);
          }}
        />
      </label>
      <label>
        Category
        <select
          required
          value={categoryId}
          onChange={(e) => {
            setCategoryId(e.target.value);
          }}
        >
          <option value="" disabled>
            {categories.isPending ? 'Loading…' : 'Choose a category'}
          </option>
          {categories.data?.map(({ id, name: label }) => (
            <option key={id} value={id}>
              {label}
            </option>
          ))}
        </select>
      </label>
      {categories.isError && (
        <ErrorMessage error={categories.error} onRetry={() => void categories.refetch()} />
      )}
      <label>
        Price (VND)
        <input
          type="number"
          required
          min={0}
          max={MAX_PRICE}
          step={1}
          value={price}
          onChange={(e) => {
            setPrice(e.target.value);
          }}
        />
      </label>
      <label>
        Description (optional)
        <textarea
          rows={4}
          maxLength={10_000}
          value={description}
          onChange={(e) => {
            setDescription(e.target.value);
          }}
        />
      </label>
      {error !== null && <ErrorMessage error={error} />}
      <button type="submit" className="primary" disabled={saving}>
        {saving ? 'Saving…' : 'Save product'}
      </button>
    </form>
  );
}
