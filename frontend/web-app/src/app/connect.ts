import { useAuth } from '@/features/auth';
import { connectAuth } from '@/lib/http';

/** Lets the HTTP client read the token and end an expired session. */
export function connectAuthToHttp(): void {
  connectAuth({
    getToken: () => useAuth.getState().token,
    // RequireAuth then redirects to the login page
    onUnauthenticated: () => {
      useAuth.getState().signOut();
    },
  });
}
