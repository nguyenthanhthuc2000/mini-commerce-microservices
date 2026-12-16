import { type SubmitEvent, useState } from 'react';
import { Link, useLocation } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';

import { initialCredentials } from './demoLogin';
import { hasFrom } from './from';
import { useLogin } from './hooks';

export function LoginPage() {
  const from: unknown = useLocation().state;
  const [initial] = useState(() => initialCredentials(hasFrom(from) ? from.from : null));
  const [email, setEmail] = useState(initial.email);
  const [password, setPassword] = useState(initial.password);
  const login = useLogin();

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    login.mutate({ email, password });
  };

  return (
    <form className="auth-form" onSubmit={submit}>
      <h1>Log in</h1>
      <label>
        Email
        <input
          type="email"
          autoComplete="email"
          required
          value={email}
          onChange={(e) => {
            setEmail(e.target.value);
          }}
        />
      </label>
      <label>
        Password
        <input
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => {
            setPassword(e.target.value);
          }}
        />
      </label>
      {login.isError && <ErrorMessage error={login.error} />}
      <button type="submit" className="primary" disabled={login.isPending}>
        {login.isPending ? 'Logging in…' : 'Log in'}
      </button>
      <p>
        No account yet?{' '}
        <Link to="/register" state={from}>
          Register
        </Link>
      </p>
    </form>
  );
}
