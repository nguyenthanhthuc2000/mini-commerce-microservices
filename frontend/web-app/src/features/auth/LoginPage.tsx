import { type SubmitEvent, useState } from 'react';
import { Link, useLocation } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';

import { useLogin } from './hooks';

export function LoginPage() {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const login = useLogin();
  const from: unknown = useLocation().state;

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    login.mutate({ email, password });
  };

  return (
    <form className="card narrow" onSubmit={submit}>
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
