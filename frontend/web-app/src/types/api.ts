// Mirrors docs/api-contracts.md. Money is always integer VND.

export interface Envelope<T> {
  data: T;
}

export interface Page<T> {
  data: T[];
  meta: { page: number; per_page: number; total: number };
}

export interface User {
  id: number;
  name: string;
  email: string;
  role: 'USER' | 'ADMIN';
}

export interface Session {
  access_token: string;
  token_type: string;
  expires_in: number;
  user: User;
}

export interface Category {
  id: number;
  name: string;
  slug: string;
}

export interface Product {
  id: number;
  category_id: number;
  sku: string;
  name: string;
  description: string | null;
  price: number;
  status: 'ACTIVE' | 'INACTIVE';
}

export type ProductStatus = Product['status'];

export interface Stock {
  product_id: number;
  available_quantity: number;
}

export type OrderStatus = 'PENDING' | 'CONFIRMED' | 'REJECTED' | 'CANCELLED';

export interface OrderItem {
  product_id: number;
  product_name: string;
  unit_price: number;
  quantity: number;
  subtotal: number;
}

/** Order as admins see it. */
export interface AdminOrder extends Order {
  user_id: number;
}

export interface Order {
  id: string;
  order_code: string;
  status: OrderStatus;
  reject_reason: string | null;
  total_amount: number;
  items: OrderItem[];
  created_at: string;
}
