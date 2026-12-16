import { NavLink, Outlet } from 'react-router';

export function AdminLayout() {
  return (
    <>
      <nav className="tabs" aria-label="Admin">
        <NavLink to="/admin/products">Products</NavLink>
        <NavLink to="/admin/orders">Orders</NavLink>
      </nav>
      <Outlet />
    </>
  );
}
