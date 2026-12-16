import '@testing-library/jest-dom/vitest';

import { cleanup } from '@testing-library/react';
import { afterAll, afterEach, beforeAll } from 'vitest';

import { connectAuthToHttp } from '@/app/connect';
import { useAuth } from '@/features/auth';
import { useCart } from '@/features/cart';

import { server } from './server';

connectAuthToHttp();
beforeAll(() => {
  server.listen({ onUnhandledFrame: 'error' });
});
afterEach(() => {
  cleanup();
  server.resetHandlers();
  useAuth.getState().signOut();
  useCart.getState().clear();
});
afterAll(() => {
  server.close();
});
