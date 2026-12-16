import { http, HttpResponse } from 'msw';
import { setupServer } from 'msw/node';

export const server = setupServer(
  // Every product drawing needs the categories
  http.get('/api/categories', () => HttpResponse.json({ data: [] })),
);
