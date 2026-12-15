import { type SubmitEvent, useState } from 'react';
import { Link, useLocation } from 'react-router';

import { ErrorMessage } from '@/components/ErrorMessage';

import { useRegister } from './hooks';

export function RegisterPage() {
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const register = useRegister();
  const from: unknown = useLocation().state;

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    register.mutate({ name, email, password });
  };

  return (
    <form className="card narrow" onSubmit={submit}>
      <h1>Register</h1>
      <label>
        Name
        <input
          autoComplete="name"
          required
          maxLength={150}
          value={name}
          onChange={(e) => {
            setName(e.target.value);
          }}
        />
      </label>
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
        Password (at least 8 characters)
        <input
          type="password"
          autoComplete="new-password"
          required
          minLength={8}
          value={password}
          onChange={(e) => {
            setPassword(e.target.value);
          }}
        />
      </label>
      {register.isError && <ErrorMessage error={register.error} />}
      <button type="submit" className="primary" disabled={register.isPending}>
        {register.isPending ? 'Registering…' : 'Register'}
      </button>
      <p>
        Already registered?{' '}
        <Link to="/login" state={from}>
          Log in
        </Link>
      </p>
    </form>
  );
}
