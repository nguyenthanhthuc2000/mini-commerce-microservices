import { type SubmitEvent, useState } from 'react';
import { Link, useSearchParams } from 'react-router';

import { EmptyState } from '@/components/EmptyState';
import { ErrorMessage } from '@/components/ErrorMessage';
import { Pagination } from '@/components/Pagination';
import { formatMoney } from '@/lib/format';

import { useCategories, useProducts, useStocks } from './hooks';
import { CategoryArt, ProductArt } from './ProductArt';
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
      <section className="hero">
        <div>
          <h1>Find your next device</h1>
          <p>Order online and pay in cash when it arrives.</p>
          <form className="search" role="search" onSubmit={submit}>
            <input
              type="search"
              aria-label="Search"
              placeholder="Product name"
              maxLength={100}
              value={draft}
              onChange={(e) => {
                setDraft(e.target.value);
              }}
            />
            <button type="submit">Search</button>
          </form>
        </div>
        <div className="hero-art">
          <CategoryArt slug="laptops" />
          <CategoryArt slug="phones" />
          <CategoryArt slug="audio" />
        </div>
      </section>

      <div className="toolbar">
        <div className="chips" role="group" aria-label="Category">
          {[{ id: null, name: 'All' }, ...(categories.data ?? [])].map(({ id, name }) => (
            <button
              key={id}
              type="button"
              aria-pressed={id === categoryId}
              onClick={() => {
                update({ category: id === null ? '' : String(id) });
              }}
            >
              {name}
            </button>
          ))}
        </div>
        {products.data && (
          <p className="muted">
            {products.data.meta.total} {products.data.meta.total === 1 ? 'product' : 'products'}
          </p>
        )}
      </div>

      {products.isPending && <ProductGridSkeleton />}
      {products.isError && (
        <ErrorMessage error={products.error} onRetry={() => void products.refetch()} />
      )}
      {products.isSuccess && items.length === 0 && (
        <EmptyState title="No products found.">
          <button
            type="button"
            onClick={() => {
              setDraft('');
              update({ search: '', category: '' });
            }}
          >
            Show all products
          </button>
        </EmptyState>
      )}
      <ul className="grid" aria-busy={products.isPlaceholderData}>
        {items.map((product) => (
          <li key={product.id} className="product">
            <div className="tile">
              <ProductArt categoryId={product.category_id} />
            </div>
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

function ProductGridSkeleton() {
  return (
    <div role="status">
      <span className="visually-hidden">Loading products…</span>
      <div className="grid" aria-hidden="true">
        {Array.from({ length: 8 }, (_, index) => (
          <div key={index} className="product skeleton">
            <div className="tile" />
            <span />
            <span />
          </div>
        ))}
      </div>
    </div>
  );
}
