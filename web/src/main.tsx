import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './styles/global.css';
import { detectInitialLang, loadCoreLocale } from '@/i18n';
import { App } from './app/App';

async function bootstrap(): Promise<void> {
  const initialLang = detectInitialLang();
  const localePromise = loadCoreLocale(initialLang);

  if (import.meta.env.VITE_API_MOCKS === 'on') {
    const { startBrowserMocks } = await import('./app/mocks/browser');
    await startBrowserMocks();
  }

  await localePromise;

  const rootElement = document.getElementById('root');
  if (!rootElement) {
    throw new Error('Root mount element #root not found');
  }

  createRoot(rootElement).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}

void bootstrap();
