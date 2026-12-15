/** Informational only: the server decides about stock when the order is placed. */
export function StockLabel({
  available,
  failed,
}: {
  available: number | undefined;
  failed: boolean;
}) {
  if (failed) return <span className="muted">Stock unknown</span>;
  if (available === undefined) return <span className="muted">Checking stock…</span>;
  if (available === 0) return <span className="bad">Out of stock</span>;
  return <span className="good">{available} in stock</span>;
}
