import { Link, NavLink, Outlet } from 'react-router';

import { useAuth, useSignOut } from '@/features/auth';
import { useCart } from '@/features/cart';

export function Layout() {
  const user = useAuth((state) => state.user);
  const cartSize = useCart((state) => state.items.length);
  const signOut = useSignOut();

  return (
    <>
      <header>
        <nav aria-label="Main">
          <NavLink to="/" end>
            Mini Commerce
          </NavLink>
          <NavLink to="/cart">Cart ({cartSize})</NavLink>
          {user ? (
            <>
              <NavLink to="/orders">My orders</NavLink>
              <span className="push">{user.name}</span>
              <button type="button" onClick={signOut}>
                Log out
              </button>
            </>
          ) : (
            <Link className="push" to="/login">
              Log in
            </Link>
          )}
        </nav>
      </header>
      <main>
        <Outlet />
      </main>
    </>
  );
}
