import { create } from 'zustand';
import { createJSONStorage, persist } from 'zustand/middleware';

import type { User } from '@/types/api';

interface AuthState {
  token: string | null;
  user: User | null;
  signIn: (token: string, user: User) => void;
  signOut: () => void;
}

/** Memory plus sessionStorage: the token is gone when the tab closes. */
export const useAuth = create<AuthState>()(
  persist(
    (set) => ({
      token: null,
      user: null,
      signIn: (token, user) => {
        set({ token, user });
      },
      signOut: () => {
        set({ token: null, user: null });
      },
    }),
    { name: 'auth', storage: createJSONStorage(() => sessionStorage) },
  ),
);
