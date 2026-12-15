import { create } from 'zustand';
import { persist } from 'zustand/middleware';

// Limits of POST /api/orders
export const MAX_ITEMS = 20;
export const MAX_QUANTITY = 100;

export interface CartItem {
  product_id: number;
  quantity: number;
}

interface CartState {
  items: CartItem[];
  /** Idempotency-Key of the current checkout attempt; null until it is first needed. */
  checkoutKey: string | null;
  /** Returns false if the cart is full. */
  add: (productId: number, quantity: number) => boolean;
  setQuantity: (productId: number, quantity: number) => void;
  remove: (productId: number) => void;
  clear: () => void;
  /** The same key for every retry, until the cart changes. */
  ensureCheckoutKey: () => string;
}

const clamp = (quantity: number): number =>
  Math.min(MAX_QUANTITY, Math.max(1, Math.trunc(quantity) || 1));

export const useCart = create<CartState>()(
  persist(
    (set, get) => {
      // A different cart is a different order, so every change drops the key
      const change = (items: CartItem[]) => {
        set({ items, checkoutKey: null });
      };
      return {
        items: [],
        checkoutKey: null,
        add: (productId, quantity) => {
          const { items } = get();
          const existing = items.find((item) => item.product_id === productId);
          if (existing) {
            get().setQuantity(productId, existing.quantity + quantity);
            return true;
          }
          if (items.length >= MAX_ITEMS) return false;
          change([...items, { product_id: productId, quantity: clamp(quantity) }]);
          return true;
        },
        setQuantity: (productId, quantity) => {
          change(
            get().items.map((item) =>
              item.product_id === productId ? { ...item, quantity: clamp(quantity) } : item,
            ),
          );
        },
        remove: (productId) => {
          change(get().items.filter((item) => item.product_id !== productId));
        },
        clear: () => {
          change([]);
        },
        ensureCheckoutKey: () => {
          const key = get().checkoutKey ?? crypto.randomUUID();
          set({ checkoutKey: key });
          return key;
        },
      };
    },
    { name: 'cart' },
  ),
);

/** Informational total; the server computes the real one. Null while a price is missing. */
export function cartTotal(items: CartItem[], prices: ReadonlyMap<number, number>): number | null {
  let total = 0;
  for (const item of items) {
    const price = prices.get(item.product_id);
    if (price === undefined) return null;
    total += price * item.quantity;
  }
  return total;
}
