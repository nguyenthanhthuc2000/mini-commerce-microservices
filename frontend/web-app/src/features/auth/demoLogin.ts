import type { Credentials } from './api';

/**
 * What the login form starts with. With DEMO_LOGIN=true in .env these are the seeded demo
 * accounts: the admin when the visitor was on the way to an admin page, otherwise a customer.
 */
export function initialCredentials(from: string | null): Credentials {
  if (import.meta.env.VITE_DEMO_LOGIN !== 'true') return { email: '', password: '' };
  const isAdminPage = from?.startsWith('/admin') ?? false;
  return {
    email: isAdminPage ? 'admin@example.com' : 'user1@example.com',
    password: 'password123',
  };
}
