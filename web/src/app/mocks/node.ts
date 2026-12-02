import { setupServer } from 'msw/node';
import { handlers } from './handlers';

export const server = setupServer(...handlers);

export function startServerMocks(): void {
  server.listen({ onUnhandledFrame: 'bypass' });
}
