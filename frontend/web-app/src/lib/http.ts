import axios from 'axios';

import { parseError } from './errors';

interface AuthHooks {
  getToken: () => string | null;
  onUnauthenticated: () => void;
}

let auth: AuthHooks = { getToken: () => null, onUnauthenticated: () => undefined };

/** Called once by the auth feature, so this module does not depend on it. */
export function connectAuth(hooks: AuthHooks): void {
  auth = hooks;
}

/** The only HTTP client. Every failure is an ApiError. */
export const http = axios.create({ baseURL: '/api', timeout: 15_000 });

http.interceptors.request.use((config) => {
  const token = auth.getToken();
  if (token !== null) config.headers.set('Authorization', `Bearer ${token}`);
  return config;
});

http.interceptors.response.use(undefined, (cause: unknown) => {
  const response = axios.isAxiosError(cause) ? cause.response : undefined;
  const error = parseError(response?.status, response?.data);
  // A wrong password is a 401 as well, with the code INVALID_CREDENTIALS: the session is fine
  if (error.code === 'UNAUTHENTICATED') auth.onUnauthenticated();
  return Promise.reject(error);
});
