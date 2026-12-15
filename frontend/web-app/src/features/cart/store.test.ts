import { beforeEach, describe, expect, it } from 'vitest';

import { cartTotal, MAX_ITEMS, useCart } from './store';

const cart = () => useCart.getState();

describe('cart', () => {
  beforeEach(() => {
    cart().clear();
  });

  it('adds, merges, changes and removes items within the limits of the API', () => {
    expect(cart().add(1, 2)).toBe(true);
    cart().add(1, 3);
    cart().add(2, 500);
    expect(cart().items).toEqual([
      { product_id: 1, quantity: 5 },
      { product_id: 2, quantity: 100 },
    ]);
    cart().setQuantity(1, 0);
    cart().setQuantity(2, Number.NaN);
    expect(cart().items.map((item) => item.quantity)).toEqual([1, 1]);
    cart().remove(1);
    expect(cart().items).toEqual([{ product_id: 2, quantity: 1 }]);
  });

  it('refuses more than 20 different products', () => {
    for (let id = 1; id <= MAX_ITEMS; id++) cart().add(id, 1);
    expect(cart().add(99, 1)).toBe(false);
    expect(cart().add(1, 1)).toBe(true);
    expect(cart().items).toHaveLength(MAX_ITEMS);
  });

  it('keeps the checkout key until the cart changes', () => {
    cart().add(1, 1);
    const key = cart().ensureCheckoutKey();
    expect(cart().ensureCheckoutKey()).toBe(key);
    cart().setQuantity(1, 2);
    expect(cart().ensureCheckoutKey()).not.toBe(key);
  });

  it('survives a reload', async () => {
    cart().add(1, 2);
    const key = cart().ensureCheckoutKey();
    const saved = localStorage.getItem('cart');
    cart().clear();
    localStorage.setItem('cart', saved ?? '');
    await useCart.persist.rehydrate();
    expect(cart().items).toEqual([{ product_id: 1, quantity: 2 }]);
    expect(cart().ensureCheckoutKey()).toBe(key);
  });

  it('computes the total, or nothing while a price is missing', () => {
    const items = [
      { product_id: 1, quantity: 2 },
      { product_id: 2, quantity: 3 },
    ];
    expect(
      cartTotal(
        items,
        new Map([
          [1, 1000],
          [2, 10],
        ]),
      ),
    ).toBe(2030);
    expect(cartTotal(items, new Map([[1, 1000]]))).toBeNull();
  });
});
