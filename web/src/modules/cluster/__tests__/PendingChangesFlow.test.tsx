import { useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { resetMockState } from '@/app/mocks/handlers';
import {
  applyMockClusterPending,
  getMockClusterPending,
  markAllEnabledMockNodesPending,
  setMockClusterApplyError,
} from '@/app/mocks/pendingStore';
import { ApplyChangesModal, PendingChangesBar, useClusterPending } from '../index';

function ClusterPendingHarness() {
  const [modalOpen, setModalOpen] = useState(false);
  const { pending, isApplying, applyError, clearError, applyChanges } = useClusterPending({
    onApplySuccess: () => setModalOpen(false),
  });

  return (
    <div>
      <PendingChangesBar pending={pending} applying={isApplying} onOpenModal={() => setModalOpen(true)} />
      <ApplyChangesModal
        open={modalOpen}
        onOpenChange={(next) => {
          if (!next) clearError();
          setModalOpen(next);
        }}
        pending={pending}
        applying={isApplying}
        applyError={applyError}
        onConfirmApply={applyChanges}
      />
    </div>
  );
}

function jsonResp(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function renderHarness() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  });

  return render(
    <I18nProvider initialLang="en">
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <ClusterPendingHarness />
        </ToastProvider>
      </QueryClientProvider>
    </I18nProvider>,
  );
}

describe('Cluster explicit pending changes flow', () => {
  beforeEach(() => {
    resetMockState();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      const method = (init?.method ?? 'GET').toUpperCase();
      if (url === '/api/v1/cluster/pending' && method === 'GET') {
        return jsonResp(getMockClusterPending());
      }
      if (url === '/api/v1/cluster/apply' && method === 'POST') {
        const res = applyMockClusterPending();
        if (!res.ok) {
          return jsonResp({ code: res.code, error: res.error }, res.status);
        }
        return jsonResp(res.data);
      }
      return jsonResp({ code: 'not_found', error: `Unhandled ${method} ${url}` }, 404);
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('hides bar when no pending changes exist', async () => {
    renderHarness();
    await waitFor(() => {
      expect(screen.queryByTestId('pending-changes-bar')).not.toBeInTheDocument();
    });
  });

  it('shows bar, opens modal with node details, and clears bar on Apply & Restart', async () => {
    const user = userEvent.setup({ delay: null });
    markAllEnabledMockNodesPending('config_changed');
    renderHarness();

    const bar = await screen.findByTestId('pending-changes-bar');
    expect(bar).toHaveTextContent('Pending core changes');

    await user.click(screen.getByTestId('pending-changes-open-modal'));
    const modal = await screen.findByTestId('apply-changes-modal');
    expect(modal).toHaveTextContent('core-de-02');
    expect(modal).toHaveTextContent('edge-eu-01');
    expect(modal).toHaveTextContent('Graceful reload');

    await user.click(screen.getByTestId('apply-changes-confirm-btn'));

    await waitFor(() => {
      expect(screen.queryByTestId('apply-changes-modal')).not.toBeInTheDocument();
      expect(screen.queryByTestId('pending-changes-bar')).not.toBeInTheDocument();
    });
  });

  it('keeps modal open with error on partial/apply failure and allows retry', async () => {
    const user = userEvent.setup({ delay: null });
    markAllEnabledMockNodesPending('config_changed');
    setMockClusterApplyError('dial tcp 198.51.100.10:9223: connect: connection refused');
    renderHarness();

    await screen.findByTestId('pending-changes-bar');
    await user.click(screen.getByTestId('pending-changes-open-modal'));
    await screen.findByTestId('apply-changes-modal');

    await user.click(screen.getByTestId('apply-changes-confirm-btn'));

    await waitFor(() => {
      expect(screen.getByTestId('apply-changes-modal')).toHaveTextContent(
        'dial tcp 198.51.100.10:9223: connect: connection refused',
      );
      expect(screen.getByTestId('pending-changes-bar')).toBeInTheDocument();
    });
    // Error is rendered inside ApplyChangesModal's inline banner without popping a redundant error toast over the modal
    expect(document.querySelector('[data-slot="toast"][data-type="error"]')).toBeNull();

    // Clear simulated failure and retry apply -> converges and hides modal + bar.
    setMockClusterApplyError(null);
    await user.click(screen.getByTestId('apply-changes-confirm-btn'));

    await waitFor(() => {
      expect(screen.queryByTestId('apply-changes-modal')).not.toBeInTheDocument();
      expect(screen.queryByTestId('pending-changes-bar')).not.toBeInTheDocument();
    });
  });

  it('renders exactly one loading skeleton and hides empty state while fetching pending changes', () => {
    render(
      <I18nProvider initialLang="en">
        <ApplyChangesModal
          open
          onOpenChange={vi.fn()}
          pending={null}
          loading
          applying={false}
          applyError={null}
          onConfirmApply={vi.fn()}
        />
      </I18nProvider>,
    );

    const skeletons = screen.getAllByTestId('apply-changes-loading');
    expect(skeletons).toHaveLength(1);
    expect(skeletons[0]).toHaveAttribute('aria-busy', 'true');
    expect(screen.queryByText('All enabled nodes are up to date.')).not.toBeInTheDocument();
    expect(screen.getByTestId('apply-changes-confirm-btn')).toBeDisabled();
  });

  it('renders localized observed_drift reason badge in EN and RU', async () => {
    const user = userEvent.setup({ delay: null });
    markAllEnabledMockNodesPending('observed_drift');
    const { unmount } = renderHarness();

    await screen.findByTestId('pending-changes-bar');
    await user.click(screen.getByTestId('pending-changes-open-modal'));
    const modal = await screen.findByTestId('apply-changes-modal');
    expect(modal).toHaveTextContent('On-disk config drifted from target');
    unmount();

    const pendingRu = getMockClusterPending();
    render(
      <I18nProvider initialLang="ru">
        <ApplyChangesModal
          open
          onOpenChange={vi.fn()}
          pending={pendingRu}
          applying={false}
          applyError={null}
          onConfirmApply={vi.fn()}
        />
      </I18nProvider>,
    );
    expect(screen.getByTestId('apply-changes-modal')).toHaveTextContent(
      'Конфигурация на диске отличается от целевой',
    );
  });

  it('renders localized core-type StatusBadge label instead of hardcoded English Unknown fallback', () => {
    render(
      <I18nProvider initialLang="ru">
        <ApplyChangesModal
          open
          onOpenChange={vi.fn()}
          pending={{
            has_pending: true,
            pending_count: 1,
            disruptive_count: 0,
            nodes: [
              {
                node_id: 9,
                node_name: 'agent-only-09',
                core_type: '' as unknown as 'xray',
                reason: 'not_applied',
                restart_mode: 'reload_graceful',
                disruptive: false,
                last_error: '',
              },
            ],
          }}
          applying={false}
          applyError={null}
          onConfirmApply={vi.fn()}
        />
      </I18nProvider>,
    );

    const modal = screen.getByTestId('apply-changes-modal');
    expect(modal).toHaveTextContent('Неизвестно');
    expect(modal).not.toHaveTextContent('Unknown');
  });
});
