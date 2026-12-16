import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';

import { failure, order, product, renderApp, signIn, signInAsAdmin } from '@/test/app';
import { server } from '@/test/server';
import type { Product } from '@/types/api';

const meta = { page: 1, per_page: 20, total: 1 };

describe('admin access', () => {
  it('is closed to customers, who do not see the link either', async () => {
    signIn();
    renderApp('/admin/products'); // any request would fail the test
    expect(await screen.findByText('This page is for administrators only.')).toBeVisible();
    expect(screen.queryByRole('link', { name: 'Admin' })).not.toBeInTheDocument();
  });

  it('asks visitors to log in', async () => {
    renderApp('/admin/orders');
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeVisible();
  });
});

describe('admin products', () => {
  let saved: Product;
  let stock: number;
  const calls: [string, unknown][] = [];

  beforeEach(() => {
    signInAsAdmin();
    saved = product;
    stock = 3;
    calls.length = 0;
    server.use(
      http.get('/api/categories', () =>
        HttpResponse.json({ data: [{ id: 1, name: 'Phones', slug: 'phones' }] }),
      ),
      http.get('/api/inventory/stocks', () =>
        HttpResponse.json({ data: [{ product_id: 101, available_quantity: stock }] }),
      ),
      http.get('/api/admin/products/101', () => HttpResponse.json({ data: saved })),
      http.put('/api/products/101', async ({ request }) => {
        const body = (await request.json()) as Partial<Product>;
        calls.push(['PUT', body]);
        saved = { ...saved, ...body };
        return HttpResponse.json({ data: saved });
      }),
      http.delete('/api/products/101', () => {
        calls.push(['DELETE', null]);
        saved = { ...saved, status: 'INACTIVE' };
        return HttpResponse.json({ data: saved });
      }),
    );
  });

  it('lists products that are not sold too, filtered by status', async () => {
    const seen: string[] = [];
    server.use(
      http.get('/api/admin/products', ({ request }) => {
        seen.push(new URL(request.url).searchParams.get('status') ?? 'all');
        return HttpResponse.json({ data: [{ ...product, status: 'INACTIVE' }], meta });
      }),
    );
    renderApp('/admin');
    const row = within(await screen.findByRole('row', { name: /iPhone 16/ }));
    expect(row.getByText('Not sold')).toBeVisible();
    expect(await row.findByText('Phones')).toBeVisible();
    expect(await row.findByText('3 in stock')).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'Not sold' }));
    await screen.findByRole('button', { name: 'Not sold', pressed: true });
    expect(seen).toEqual(['all', 'INACTIVE']);
  });

  it('creates a product and continues with its stock', async () => {
    server.use(
      http.post(
        '/api/products',
        () =>
          HttpResponse.json(
            { error: { code: 'VALIDATION_ERROR', message: 'x', details: { sku: ['Taken.'] } } },
            { status: 400 },
          ),
        { once: true },
      ),
      http.post('/api/products', async ({ request }) => {
        calls.push(['POST', await request.json()]);
        return HttpResponse.json({ data: saved }, { status: 201 });
      }),
    );
    renderApp('/admin/products/new');
    const actor = userEvent.setup();
    await actor.type(await screen.findByLabelText('Name'), 'iPhone 16');
    await actor.type(screen.getByLabelText(/^SKU/), 'IPHONE');
    await screen.findByRole('option', { name: 'Phones' });
    await actor.selectOptions(screen.getByLabelText('Category'), 'Phones');
    await actor.type(screen.getByLabelText(/^Price/), '20000000');
    await actor.click(screen.getByRole('button', { name: 'Save product' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Taken.');
    await actor.click(screen.getByRole('button', { name: 'Save product' }));
    expect(await screen.findByRole('heading', { name: 'Stock' })).toBeVisible();
    expect(calls).toEqual([
      [
        'POST',
        { sku: 'IPHONE', name: 'iPhone 16', category_id: 1, price: 20_000_000, description: null },
      ],
    ]);
  });

  it('changes a product without its sku, and stops and resumes selling', async () => {
    renderApp('/admin/products/101');
    const actor = userEvent.setup();
    const price = await screen.findByLabelText(/^Price/);
    await actor.clear(price);
    await actor.type(price, '5000');
    expect(screen.getByLabelText(/^SKU/)).toBeDisabled();
    await actor.click(screen.getByRole('button', { name: 'Save product' }));
    expect(await screen.findByText(/^Saved/)).toBeVisible();
    await actor.click(screen.getByRole('button', { name: 'Stop selling' }));
    await actor.click(await screen.findByRole('button', { name: 'Sell again' }));
    expect(await screen.findByRole('button', { name: 'Stop selling' })).toBeVisible();
    const fields = { category_id: 1, name: 'iPhone 16', description: 'Demo', price: 5000 };
    expect(calls).toEqual([
      ['PUT', fields],
      ['DELETE', null],
      ['PUT', { ...fields, status: 'ACTIVE' }],
    ]);
  });

  it('adds and removes stock, and explains a refusal', async () => {
    server.use(
      http.post('/api/inventory/stocks/101/adjustments', async ({ request }) => {
        const body = (await request.json()) as { delta: number };
        calls.push(['adjust', body]);
        if (stock + body.delta < 0) {
          return HttpResponse.json(failure('STOCK_WOULD_BE_NEGATIVE'), { status: 409 });
        }
        stock += body.delta;
        return HttpResponse.json({
          data: { product_id: 101, available_quantity: stock, reserved_quantity: 2 },
        });
      }),
    );
    renderApp('/admin/products/101');
    const actor = userEvent.setup();
    await actor.type(await screen.findByLabelText('Units'), '5');
    await actor.type(screen.getByLabelText('Reason'), 'Delivery');
    await actor.click(screen.getByRole('button', { name: 'Update stock' }));
    expect(await screen.findByText(/8 available, 2 reserved/)).toBeVisible();
    expect(await screen.findByText('8 in stock')).toBeVisible();

    await actor.selectOptions(screen.getByLabelText('Change'), 'Remove units');
    await actor.type(screen.getByLabelText('Units'), '9');
    await actor.type(screen.getByLabelText('Reason'), 'Broken');
    await actor.click(screen.getByRole('button', { name: 'Update stock' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('not that many units');
    expect(calls).toEqual([
      ['adjust', { delta: 5, reason: 'Delivery' }],
      ['adjust', { delta: -9, reason: 'Broken' }],
    ]);
  });
});

describe('admin orders', () => {
  const rejected = { ...order, status: 'REJECTED', reject_reason: 'TIMEOUT', user_id: 42 };

  it('lists the orders of every customer by status, and opens one without a cancel button', async () => {
    signInAsAdmin();
    const seen: string[] = [];
    server.use(
      http.get('/api/admin/orders', ({ request }) => {
        seen.push(new URL(request.url).searchParams.get('status') ?? 'all');
        return HttpResponse.json({ data: [rejected], meta });
      }),
      http.get('/api/admin/orders/order-1', () => HttpResponse.json({ data: rejected })),
    );
    renderApp('/admin/orders');
    expect(await screen.findByText('#42')).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'Rejected' }));
    await screen.findByRole('button', { name: 'Rejected', pressed: true });
    expect(seen).toEqual(['all', 'REJECTED']);

    await userEvent.click(screen.getByRole('link', { name: order.order_code }));
    expect(await screen.findByText(/Customer #42/)).toBeVisible();
    expect(screen.getByText('Inventory did not answer in time')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Cancel order' })).not.toBeInTheDocument();
  });

  it('shows an error that can be retried', async () => {
    signInAsAdmin();
    server.use(
      http.get(
        '/api/admin/orders',
        () => HttpResponse.json(failure('SERVICE_UNAVAILABLE'), { status: 503 }),
        { once: true },
      ),
      http.get('/api/admin/orders', () =>
        HttpResponse.json({ data: [], meta: { ...meta, total: 0 } }),
      ),
    );
    renderApp('/admin/orders');
    await userEvent.click(await screen.findByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('No orders found.')).toBeVisible();
  });
});
