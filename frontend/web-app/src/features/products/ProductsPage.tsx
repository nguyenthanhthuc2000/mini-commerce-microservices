import { type SubmitEvent, useState } from 'react';
import { Link, useSearchParams } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { Pagination } from '@/components/Pagination';
import { formatMoney } from '@/lib/format';

import { useCategories, useProducts, useStocks } from './hooks';
import { StockLabel } from './StockLabel';

function positiveInt(value: string | null): number | null {
  const n = Number(value);
  return Number.isSafeInteger(n) && n > 0 ? n : null;
}

export function ProductsPage() {
  const [params, setParams] = useSearchParams();
  const search = params.get('search') ?? '';
  const categoryId = positiveInt(params.get('category'));
  const page = positiveInt(params.get('page')) ?? 1;
  const [draft, setDraft] = useState(search);

  const categories = useCategories();
  const products = useProducts({ search, categoryId, page });
  const items = products.data?.data ?? [];
  const stocks = useStocks(items.map((product) => product.id));

  const update = (changes: Record<string, string>) => {
    setParams((current) => {
      const next = new URLSearchParams(current);
      for (const [name, value] of Object.entries({ page: '', ...changes })) {
        if (value === '') next.delete(name);
        else next.set(name, value);
      }
      return next;
    });
  };
  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    update({ search: draft.trim() });
  };

  return (
    <>
      <h1>Products</h1>
      <form className="filters" role="search" onSubmit={submit}>
        <label>
          Search
          <input
            type="search"
            maxLength={100}
            value={draft}
            onChange={(e) => {
              setDraft(e.target.value);
            }}
          />
        </label>
        <label>
          Category
          <select
            value={categoryId ?? ''}
            onChange={(e) => {
              update({ category: e.target.value });
            }}
          >
            <option value="">All</option>
            {categories.data?.map((category) => (
              <option key={category.id} value={category.id}>
                {category.name}
              </option>
            ))}
          </select>
        </label>
        <button type="submit">Search</button>
      </form>

      {products.isPending && <Loading />}
      {products.isError && (
        <ErrorMessage error={products.error} onRetry={() => void products.refetch()} />
      )}
      {products.isSuccess && items.length === 0 && <p>No products found.</p>}
      <ul className="grid">
        {items.map((product) => (
          <li key={product.id} className="card">
            <h2>
              <Link to={`/products/${product.id}`}>{product.name}</Link>
            </h2>
            <p className="price">{formatMoney(product.price)}</p>
            <StockLabel available={stocks.data?.get(product.id)} failed={stocks.isError} />
          </li>
        ))}
      </ul>
      {products.data && (
        <Pagination
          page={products.data.meta.page}
          perPage={products.data.meta.per_page}
          total={products.data.meta.total}
          onChange={(next) => {
            update({ page: String(next) });
          }}
        />
      )}
    </>
  );
}
