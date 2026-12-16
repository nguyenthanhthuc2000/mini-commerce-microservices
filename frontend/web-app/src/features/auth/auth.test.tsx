import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { failure, order, renderApp, session, signIn } from '@/test/app';
import { server } from '@/test/server';

import { useAuth } from './store';

async function submitLogin() {
  const actor = userEvent.setup();
  await actor.type(await screen.findByLabelText('Email'), 'user@example.com');
  await actor.type(screen.getByLabelText('Password'), 'password123');
  await actor.click(screen.getByRole('button', { name: 'Log in' }));
}

describe('demo login', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it('fills in a customer, or the admin for an admin page, only when switched on', async () => {
    vi.stubEnv('VITE_DEMO_LOGIN', 'true');
    const customer = renderApp('/orders');
    expect(await screen.findByLabelText('Email')).toHaveValue('user1@example.com');
    expect(screen.getByLabelText('Password')).toHaveValue('password123');
    customer.unmount();
    const admin = renderApp('/admin');
    expect(await screen.findByLabelText('Email')).toHaveValue('admin@example.com');
    admin.unmount();

    vi.stubEnv('VITE_DEMO_LOGIN', 'false');
    renderApp('/login');
    expect(await screen.findByLabelText('Email')).toHaveValue('');
    expect(screen.getByLabelText('Password')).toHaveValue('');
  });
});

describe('auth', () => {
  it('asks visitors to log in, then continues to the page they wanted', async () => {
    let authorization: string | null = null;
    server.use(
      http.post('/api/auth/login', () => HttpResponse.json({ data: session })),
      http.get('/api/orders', ({ request }) => {
        authorization = request.headers.get('Authorization');
        return HttpResponse.json({ data: [order], meta: { page: 1, per_page: 10, total: 1 } });
      }),
    );
    renderApp('/orders');
    await submitLogin();
    expect(await screen.findByText('ORD-20261216-000001')).toBeVisible();
    expect(authorization).toBe('Bearer token-1');
    expect(sessionStorage.getItem('auth')).toContain('token-1');
    expect(JSON.stringify(localStorage)).not.toContain('token-1');
  });

  it('shows a message for a wrong password and stays on the page', async () => {
    server.use(
      http.post('/api/auth/login', () =>
        HttpResponse.json(failure('INVALID_CREDENTIALS'), { status: 401 }),
      ),
    );
    renderApp('/login');
    await submitLogin();
    expect(await screen.findByRole('alert')).toHaveTextContent('Email or password is incorrect.');
    expect(screen.getByLabelText('Email')).toHaveValue('user@example.com');
  });

  it('registers and logs in', async () => {
    server.use(
      http.post('/api/auth/register', () =>
        HttpResponse.json({ data: session.user }, { status: 201 }),
      ),
      http.post('/api/auth/login', () => HttpResponse.json({ data: session })),
    );
    renderApp('/register');
    const actor = userEvent.setup();
    await actor.type(await screen.findByLabelText('Name'), 'Demo User');
    await actor.type(screen.getByLabelText('Email'), 'user@example.com');
    await actor.type(screen.getByLabelText(/^Password/), 'password123');
    server.use(
      http.get('/api/products', () =>
        HttpResponse.json({ data: [], meta: { page: 1, per_page: 12, total: 0 } }),
      ),
      http.get('/api/categories', () => HttpResponse.json({ data: [] })),
    );
    await actor.click(screen.getByRole('button', { name: 'Register' }));
    expect(await screen.findByText('No products found.')).toBeVisible();
    expect(screen.getByText('Demo User')).toBeVisible();
  });

  it('ends the session when the token is no longer accepted', async () => {
    signIn();
    server.use(
      http.get('/api/orders', () => HttpResponse.json(failure('UNAUTHENTICATED'), { status: 401 })),
    );
    renderApp('/orders');
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeVisible();
    expect(useAuth.getState().token).toBeNull();
  });
});
