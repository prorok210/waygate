import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { WebhookDetailDrawer } from '../ui/WebhookDetailDrawer';

const SAMPLE_WEBHOOK: Schemas['EventWebhookDTO'] = {
  id: 3,
  name: 'ops-pager',
  url: 'https://hooks.example.com/waygate/ops',
  events: ['node.offline', 'alert.fired'],
  enabled: true,
  timeout_seconds: 10,
  last_status_code: 200,
  last_error: '',
  last_delivery_at: '2026-12-02T15:00:00Z',
  created_at: '2026-11-20T10:00:00Z',
  updated_at: '2026-12-02T15:00:00Z',
};

describe('WebhookDetailDrawer', () => {
  it('renders deduplicated endpoint details and triggers Test, Deliveries, Rotate Secret, and Edit', async () => {
    const user = createUser();
    const onClose = vi.fn();
    const onTest = vi.fn();
    const onOpenDeliveries = vi.fn();
    const onRotateSecret = vi.fn();
    const onEdit = vi.fn();

    renderWithProviders(
      <WebhookDetailDrawer
        webhook={SAMPLE_WEBHOOK}
        onClose={onClose}
        onTest={onTest}
        onOpenDeliveries={onOpenDeliveries}
        onRotateSecret={onRotateSecret}
        onEdit={onEdit}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'ops-pager' })).toBeInTheDocument();
    expect(within(dialog).getAllByText('https://hooks.example.com/waygate/ops')).toHaveLength(1);
    expect(within(dialog).getByText('node.offline')).toBeInTheDocument();
    expect(within(dialog).getByText('alert.fired')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Send Test' }));
    expect(onTest).toHaveBeenCalledWith(SAMPLE_WEBHOOK);

    await user.click(within(dialog).getByRole('button', { name: 'Deliveries' }));
    expect(onOpenDeliveries).toHaveBeenCalledWith(SAMPLE_WEBHOOK);

    await user.click(within(dialog).getByRole('button', { name: 'Rotate Secret' }));
    expect(onRotateSecret).toHaveBeenCalledWith(SAMPLE_WEBHOOK);

    await user.click(within(dialog).getByTestId('webhook-detail-edit-button'));
    expect(onEdit).toHaveBeenCalledWith(SAMPLE_WEBHOOK);
  });

  it('renders No deliveries yet once when webhook has no delivery history', async () => {
    renderWithProviders(
      <WebhookDetailDrawer
        webhook={{ ...SAMPLE_WEBHOOK, last_delivery_at: null, last_status_code: null }}
        onClose={vi.fn()}
        onTest={vi.fn()}
        onOpenDeliveries={vi.fn()}
        onRotateSecret={vi.fn()}
        onEdit={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getAllByText('No deliveries yet')).toHaveLength(1);
  });
});
