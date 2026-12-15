import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { delay, http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useCart } from '@/features/cart';
import { failure, order, product, renderApp, signIn } from '@/test/app';
import { server } from '@/test/server';

describe('checkout', () => {
  beforeEach(() => {
    signIn();
    useCart.getState().add(101, 2);
    server.use(
      http.get('/api/products/101', () => HttpResponse.json({ data: product })),
      http.get('/api/orders/order-1', () =>
        HttpResponse.json({ data: { ...order, status: 'CONFIRMED' } }),
      ),
    );
  });

  const placeOrder = async () => {
    const summary = screen.getByRole('region', { name: 'Order summary' });
    expect(await within(summary).findByText(/40\.000\.000/)).toBeVisible();
    return screen.getByRole('button', { name: 'Place order' });
  };

  it('sends one request for a double click and opens the order', async () => {
    const bodies: unknown[] = [];
    server.use(
      http.post('/api/orders', async ({ request }) => {
        bodies.push(await request.json());
        await delay(50);
        return HttpResponse.json({ data: order }, { status: 202 });
      }),
    );
    renderApp('/cart');
    await userEvent.dblClick(await placeOrder());
    expect(await screen.findByText('Confirmed')).toBeVisible();
    expect(bodies).toEqual([{ items: [{ product_id: 101, quantity: 2 }] }]); // no price
    expect(useCart.getState().items).toEqual([]);
  });

  it('reuses the key after a failure, and takes a new one when the cart changes', async () => {
    const keys: (string | null)[] = [];
    server.use(
      http.post('/api/orders', ({ request }) => {
        keys.push(request.headers.get('Idempotency-Key'));
        return HttpResponse.json(failure('PRODUCT_SERVICE_UNAVAILABLE'), { status: 503 });
      }),
    );
    renderApp('/cart');
    const button = await placeOrder();
    for (const attempts of [1, 2]) {
      await userEvent.click(button);
      await waitFor(() => {
        expect(keys).toHaveLength(attempts);
      });
      expect(await screen.findByRole('alert')).toHaveTextContent(
        'Products cannot be checked right now',
      );
      await waitFor(() => {
        expect(button).toBeEnabled();
      });
    }
    act(() => {
      useCart.getState().setQuantity(101, 1);
    });
    await userEvent.click(button);
    await waitFor(() => {
      expect(keys).toHaveLength(3);
    });
    expect(keys[0]).toMatch(/^[0-9a-f-]{36}$/);
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
    expect(useCart.getState().items).toHaveLength(1);
  });
});

describe('order page', () => {
  beforeEach(() => {
    signIn();
    vi.useFakeTimers({ shouldAdvanceTime: true });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  const respond = (next: () => object) => {
    let calls = 0;
    server.use(
      http.get('/api/orders/order-1', () => {
        calls++;
        return HttpResponse.json({ data: { ...order, ...next() } });
      }),
    );
    return () => calls;
  };
  const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

  it('polls until the order is rejected, shows why, and offers no cancel button', async () => {
    let state: object = {};
    const calls = respond(() => state);
    renderApp('/orders/order-1');
    expect(await screen.findByText('Processing')).toBeVisible();
    state = { status: 'REJECTED', reject_reason: 'INSUFFICIENT_STOCK' };
    await advance(1500);
    expect(await screen.findByText('There is not enough stock for this order.')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Cancel order' })).not.toBeInTheDocument();
    const before = calls();
    await advance(5000);
    expect(calls()).toBe(before);
  });

  it('stops after 30 seconds and can check again', async () => {
    const calls = respond(() => ({}));
    renderApp('/orders/order-1');
    expect(await screen.findByText('Processing')).toBeVisible();
    for (let second = 0; second < 32; second++) await advance(1000);
    expect(await screen.findByText(/still processing/)).toBeVisible();
    const before = calls();
    expect(before).toBeGreaterThan(10);
    await advance(5000);
    expect(calls()).toBe(before);
    fireEvent.click(screen.getByRole('button', { name: 'Check again' }));
    await waitFor(() => {
      expect(calls()).toBeGreaterThan(before);
    });
  });

  it('cancels a confirmed order', async () => {
    let status = 'CONFIRMED';
    respond(() => ({ status }));
    server.use(
      http.post('/api/orders/order-1/cancel', () => {
        status = 'CANCELLED';
        return HttpResponse.json({ data: { ...order, status } });
      }),
    );
    renderApp('/orders/order-1');
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel order' }));
    expect(await screen.findByText('Cancelled')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Cancel order' })).not.toBeInTheDocument();
  });
});
