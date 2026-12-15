import { http } from '@/lib/http';
import type { Envelope, Session, User } from '@/types/api';

export interface Credentials {
  email: string;
  password: string;
}

export async function login(credentials: Credentials): Promise<Session> {
  const { data } = await http.post<Envelope<Session>>('/auth/login', credentials);
  return data.data;
}

export async function register(input: Credentials & { name: string }): Promise<User> {
  const { data } = await http.post<Envelope<User>>('/auth/register', input);
  return data.data;
}
