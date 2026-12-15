import { QueryClient } from '@tanstack/react-query';

import { ApiError } from '@/lib/errors';

/** Retries only what may succeed next time: network problems and 5xx. */
export const createQueryClient = () =>
  new QueryClient({
    defaultOptions: {
      queries: {
        retry: (count, error) =>
          count < 2 && error instanceof ApiError && (error.status === 0 || error.status >= 500),
      },
    },
  });
