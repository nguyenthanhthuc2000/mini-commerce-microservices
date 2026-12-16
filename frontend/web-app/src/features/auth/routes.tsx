import { Navigate, Outlet, useLocation } from 'react-router';

import { useAuth } from './store';

interface FromState {
  from: string;
}

function hasFrom(state: unknown): state is FromState {
  return (
    typeof state === 'object' && state !== null && 'from' in state && typeof state.from === 'string'
  );
}

/** Sends visitors to the login page and remembers where they wanted to go. */
export function RequireAuth() {
  const signedIn = useAuth((state) => state.token !== null);
  const location = useLocation();
  if (signedIn) return <Outlet />;
  return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
}

/** Hides the admin pages from customers. The services check the role of every request themselves. */
export function RequireAdmin() {
  const isAdmin = useAuth((state) => state.user?.role === 'ADMIN');
  return isAdmin ? <Outlet /> : <p>This page is for administrators only.</p>;
}

/** Login and register: once signed in, continue to the remembered page. */
export function GuestOnly() {
  const signedIn = useAuth((state) => state.token !== null);
  const location = useLocation();
  if (!signedIn) return <Outlet />;
  return <Navigate to={hasFrom(location.state) ? location.state.from : '/'} replace />;
}
