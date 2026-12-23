import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '@/test/testUtils';
import { NodeConfigPreviewView } from '../ui/NodeConfigWorkbench/NodeConfigPreviewView';

describe('NodeConfigPreviewView', () => {
  it('marks container busy and shows inline loading indicator when previewPending is true with fallback text', () => {
    renderWithProviders(
      <NodeConfigPreviewView
        configFormat="json"
        renderedFilename="config.json"
        candidateText='{"inbounds":[{"tag":"primary"}]}'
        candidateHash="deadbeef1234"
        secretsMasked={false}
        previewPending
        subscriptionPreviews={{
          vless: 'vless://example@192.0.2.1:443#old',
          clash: '',
          singbox: '',
          xray: '',
          endpoints_count: 1,
          synthetic: true,
        }}
        onCopy={vi.fn()}
      />,
    );

    const view = screen.getByTestId('node-config-preview-view');
    expect(view).toHaveAttribute('aria-busy', 'true');
    expect(view).toHaveAttribute('data-loading', 'true');
    expect(screen.getByTestId('node-config-preview-loading')).toBeInTheDocument();
    expect(screen.getByTestId('node-config-preview-code')).toHaveTextContent('primary');
  });

  it('sets data-loading="false" and omits aria-busy and inline loading indicator when idle', () => {
    renderWithProviders(
      <NodeConfigPreviewView
        configFormat="json"
        renderedFilename="config.json"
        candidateText='{"inbounds":[{"tag":"vision-2443"}]}'
        candidateHash="cafebabe5678"
        secretsMasked={false}
        previewPending={false}
        onCopy={vi.fn()}
      />,
    );

    const view = screen.getByTestId('node-config-preview-view');
    expect(view).not.toHaveAttribute('aria-busy');
    expect(view).toHaveAttribute('data-loading', 'false');
    expect(screen.queryByTestId('node-config-preview-loading')).not.toBeInTheDocument();
    expect(screen.getByTestId('node-config-preview-code')).toHaveTextContent('vision-2443');
  });
});
