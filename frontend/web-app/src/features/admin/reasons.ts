const reasons: Record<string, string> = {
  INSUFFICIENT_STOCK: 'Not enough stock',
  PRODUCT_NOT_FOUND: 'Product has no stock record',
  TIMEOUT: 'Inventory did not answer in time',
};

export const rejectReason = (code: string | null): string | null =>
  code === null ? null : (reasons[code] ?? code);
