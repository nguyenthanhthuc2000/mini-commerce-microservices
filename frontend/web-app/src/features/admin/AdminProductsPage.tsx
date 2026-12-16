import { type SubmitEvent, useState } from 'react';
import { Link } from 'react-router';

import { EmptyState } from '@/components/EmptyState';
import { ErrorMessage } from '@/components/ErrorMessage';
import { Loading } from '@/components/Loading';
import { Pagination } from '@/components/Pagination';
import { StockLabel, useCategories, useStocks } from '@/features/products';
import { formatMoney } from '@/lib/format';
import { useUrlFilters } from '@/lib/urlFilters';

import { useAdminProducts } from './hooks';
import { SellingLabel } from './SellingLabel';
import { StatusFilter } from './StatusFilter';

const statuses = [
  { value: 'ACTIVE', label: 'On sale' },
  { value: 'INACTIVE', label: 'Not sold' },
] as const;

export function AdminProductsPage() {
  const { params, page, update } = useUrlFilters();
  const search = params.get('search') ?? '';
  const status = statuses.find(({ value }) => value === params.get('status'))?.value ?? null;
  const [draft, setDraft] = useState(search);

  const products = useAdminProducts({ search, status, page });
  const items = products.data?.data ?? [];
  const stocks = useStocks(items.map((product) => product.id));
  const categories = new Map(useCategories().data?.map(({ id, name }) => [id, name]));

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    update({ search: draft.trim() });
  };

  return (
    <>
      <div className="toolbar">
        <h1>Products</h1>
        <Link className="button primary" to="/admin/products/new">
          New product
        </Link>
      </div>
      <div className="toolbar">
        <StatusFilter
          options={statuses}
          value={status}
          onChange={(value) => {
            update({ status: value ?? '' });
          }}
        />
        <form className="filter" role="search" onSubmit={submit}>
          <input
            type="search"
            aria-label="Search"
            placeholder="Name or SKU"
            maxLength={100}
            value={draft}
            onChange={(e) => {
              setDraft(e.target.value);
            }}
          />
          <button type="submit">Search</button>
        </form>
      </div>

      {products.isPending && <Loading />}
      {products.isError && (
        <ErrorMessage error={products.error} onRetry={() => void products.refetch()} />
      )}
      {products.isSuccess && items.length === 0 && <EmptyState title="No products found." />}
      {items.length > 0 && (
        <div className="table-scroll" aria-busy={products.isPlaceholderData}>
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">Product</th>
                <th scope="col">Category</th>
                <th scope="col">Stock</th>
                <th scope="col">Status</th>
                <th scope="col" className="number">
                  Price
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((product) => (
                <tr key={product.id}>
                  <td>
                    <Link to={`/admin/products/${product.id}`}>{product.name}</Link>
                    <span className="muted">{product.sku}</span>
                  </td>
                  <td>{categories.get(product.category_id) ?? '…'}</td>
                  <td>
                    <StockLabel available={stocks.data?.get(product.id)} failed={stocks.isError} />
                  </td>
                  <td>
                    <SellingLabel status={product.status} />
                  </td>
                  <td className="number">{formatMoney(product.price)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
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
