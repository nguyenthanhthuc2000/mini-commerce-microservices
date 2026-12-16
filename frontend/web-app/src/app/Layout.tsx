import { Link, NavLink, Outlet } from 'react-router';

import { useAuth, useSignOut } from '@/features/auth';
import { useCart } from '@/features/cart';

export function Layout() {
  const user = useAuth((state) => state.user);
  const cartSize = useCart((state) => state.items.length);
  const signOut = useSignOut();

  return (
    <>
      <a className="skip-link" href="#content">
        Skip to content
      </a>
      <header className="site-header">
        <nav className="container" aria-label="Main">
          <Link className="brand" to="/">
            Mini Commerce
          </Link>
          {user ? (
            <>
              <span className="user-name">{user.name}</span>
              {user.role === 'ADMIN' && <NavLink to="/admin">Admin</NavLink>}
              <NavLink to="/orders">My orders</NavLink>
              <button type="button" className="link-button" onClick={signOut}>
                Log out
              </button>
            </>
          ) : (
            <NavLink to="/login">Log in</NavLink>
          )}
          <NavLink className="cart-link" to="/cart" aria-label={`Cart (${cartSize})`}>
            Cart <span className="badge">{cartSize}</span>
          </NavLink>
        </nav>
      </header>
      <main id="content" className="container" tabIndex={-1}>
        <Outlet />
      </main>
    </>
  );
}
