import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';

import { useCart } from '@/features/cart';
import { failure, product, renderApp } from '@/test/app';
import { server } from '@/test/server';

const meta = { page: 1, per_page: 12, total: 1 };

describe('products', () => {
  beforeEach(() => {
    server.use(
      http.get('/api/categories', () =>
        HttpResponse.json({ data: [{ id: 1, name: 'Phones', slug: 'phones' }] }),
      ),
      http.get('/api/inventory/stocks', () =>
        HttpResponse.json({ data: [{ product_id: 101, available_quantity: 3 }] }),
      ),
      http.get('/api/products/101', () => HttpResponse.json({ data: product })),
    );
  });

  it('lists products with price and stock, and searches', async () => {
    const seen: string[] = [];
    server.use(
      http.get('/api/products', ({ request }) => {
        const search = new URL(request.url).searchParams.get('search') ?? '';
        seen.push(search);
        return HttpResponse.json(
          search === 'none' ? { data: [], meta: { ...meta, total: 0 } } : { data: [product], meta },
        );
      }),
    );
    renderApp('/');
    expect(screen.getByRole('status')).toHaveTextContent('Loading');
    expect(await screen.findByText('iPhone 16')).toBeVisible();
    expect(screen.getByText(/20\.000\.000/)).toBeVisible();
    expect(await screen.findByText('3 in stock')).toBeVisible();

    const actor = userEvent.setup();
    await actor.type(screen.getByLabelText('Search'), 'none');
    await actor.click(screen.getByRole('button', { name: 'Search' }));
    expect(await screen.findByText('No products found.')).toBeVisible();
    expect(seen).toEqual(['', 'none']);
  });

  it('shows an error that can be retried, and products even if stock is unknown', async () => {
    server.use(
      http.get(
        '/api/products',
        () => HttpResponse.json(failure('SERVICE_UNAVAILABLE'), { status: 503 }),
        { once: true },
      ),
      http.get('/api/products', () => HttpResponse.json({ data: [product], meta })),
      http.get('/api/inventory/stocks', () =>
        HttpResponse.json(failure('SERVICE_UNAVAILABLE'), { status: 503 }),
      ),
    );
    renderApp('/');
    await userEvent.click(await screen.findByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('iPhone 16')).toBeVisible();
    expect(await screen.findByText('Stock unknown')).toBeVisible();
  });

  it('adds a product to the cart', async () => {
    renderApp('/products/101');
    const quantity = await screen.findByLabelText('Quantity');
    await userEvent.type(quantity, '2', { initialSelectionStart: 0, initialSelectionEnd: 1 });
    await userEvent.click(screen.getByRole('button', { name: 'Add to cart' }));
    expect(useCart.getState().items).toEqual([{ product_id: 101, quantity: 2 }]);
    expect(screen.getByRole('link', { name: 'Cart (1)' })).toBeVisible();
  });
});
