import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './styles/global.css';
import { App } from './app/App';

async function bootstrap(): Promise<void> {
  if (import.meta.env.VITE_API_MOCKS === 'on') {
    const { startBrowserMocks } = await import('./app/mocks/browser');
    await startBrowserMocks();
  }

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
