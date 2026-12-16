import { useMutation, useQueryClient } from '@tanstack/react-query';

import { type Credentials, login, register } from './api';
import { useAuth } from './store';

export function useLogin() {
  const signIn = useAuth((state) => state.signIn);
  return useMutation({
    mutationFn: login,
    onSuccess: (session) => {
      signIn(session.access_token, session.user);
    },
  });
}

/** Registers, then logs in with the same credentials. */
export function useRegister() {
  const signIn = useAuth((state) => state.signIn);
  return useMutation({
    mutationFn: async (input: Credentials & { name: string }) => {
      await register(input);
      return login({ email: input.email, password: input.password });
    },
    onSuccess: (session) => {
      signIn(session.access_token, session.user);
    },
  });
}

export function useSignOut() {
  const signOut = useAuth((state) => state.signOut);
  const queryClient = useQueryClient();
  return () => {
    signOut();
    queryClient.clear(); // the next user must not see cached orders
  };
}
