const LOW_STOCK = 5;

/** Informational only: the server decides about stock when the order is placed. */
export function StockLabel({
  available,
  failed,
}: {
  available: number | undefined;
  failed: boolean;
}) {
  if (failed) return <span className="stock muted">Stock unknown</span>;
  if (available === undefined) return <span className="stock muted">Checking stock…</span>;
  if (available === 0) return <span className="stock bad">Out of stock</span>;
  return (
    <span className={available <= LOW_STOCK ? 'stock warn' : 'stock good'}>
      {available} in stock
    </span>
  );
}
