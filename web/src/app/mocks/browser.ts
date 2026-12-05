import { setupWorker } from 'msw/browser';
import { handlers } from './handlers';

export const worker = setupWorker(...handlers);

export async function startBrowserMocks(): Promise<void> {
  const baseUrl = import.meta.env.BASE_URL || '/';
  const normalizedBase = baseUrl.endsWith('/') ? baseUrl : `${baseUrl}/`;
  await worker.start({
    onUnhandledFrame: 'bypass',
    quiet: true,
    serviceWorker: {
      url: `${normalizedBase}mockServiceWorker.js`,
    },
  });
}
