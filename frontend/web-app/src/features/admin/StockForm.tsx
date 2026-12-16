import { type SubmitEvent, useState } from 'react';

import { ErrorMessage } from '@/components/ErrorMessage';
import { StockLabel, useStocks } from '@/features/products';

import { useAdjustStock } from './hooks';

const MAX_DELTA = 1_000_000;

/** Adds or removes units instead of setting a total, so it never overwrites reservations. */
export function StockForm({ productId }: { productId: number }) {
  const stocks = useStocks([productId]);
  const adjust = useAdjustStock(productId);
  const [direction, setDirection] = useState<'add' | 'remove'>('add');
  const [units, setUnits] = useState('');
  const [reason, setReason] = useState('');

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    const delta = direction === 'add' ? Number(units) : -Number(units);
    adjust.mutate(
      { delta, reason: reason.trim() },
      {
        onSuccess: () => {
          setUnits('');
          setReason('');
        },
      },
    );
  };

  return (
    <section className="panel" aria-labelledby="stock">
      <h2 id="stock">Stock</h2>
      <StockLabel available={stocks.data?.get(productId)} failed={stocks.isError} />
      <form className="form" onSubmit={submit}>
        <label>
          Change
          <select
            value={direction}
            onChange={(e) => {
              setDirection(e.target.value === 'remove' ? 'remove' : 'add');
            }}
          >
            <option value="add">Add units</option>
            <option value="remove">Remove units</option>
          </select>
        </label>
        <label>
          Units
          <input
            type="number"
            required
            min={1}
            max={MAX_DELTA}
            step={1}
            value={units}
            onChange={(e) => {
              setUnits(e.target.value);
            }}
          />
        </label>
        <label>
          Reason
          <input
            required
            maxLength={255}
            value={reason}
            onChange={(e) => {
              setReason(e.target.value);
            }}
          />
        </label>
        {adjust.isError && <ErrorMessage error={adjust.error} />}
        {adjust.data && (
          <p role="status" className="notice">
            Stock updated: {adjust.data.available_quantity} available,{' '}
            {adjust.data.reserved_quantity} reserved for orders.
          </p>
        )}
        <button type="submit" disabled={adjust.isPending}>
          {adjust.isPending ? 'Updating…' : 'Update stock'}
        </button>
      </form>
    </section>
  );
}
