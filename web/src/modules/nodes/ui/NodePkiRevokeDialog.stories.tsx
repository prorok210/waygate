import { expect, fn, screen, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { NodePkiRevokeDialog } from './NodePkiRevokeDialog';

const reverseDetail = buildMockNodeDetail(1)!;
const sampleNode = {
  ...reverseDetail.node,
  name: 'edge-rev-eu-01',
  connection_mode: 'reverse' as const,
  last_cert_serial_hex: '04a1b201',
  last_cert_expires_at: '2027-06-01T00:00:00Z',
};

const meta = preview.meta({
  title: 'Nodes/NodePkiRevokeDialog',
  component: NodePkiRevokeDialog,
  args: {
    open: true,
    onOpenChange: fn(),
    node: sampleNode,
    mtlsCert: {
      status: 'valid',
      days_left: 180,
      serial: '04a1b201',
      not_after: '2027-06-01T00:00:00Z',
      subject_cn: 'edge-rev-eu-01',
    },
    reason: '',
    onReasonChange: fn(),
    manualSerial: '',
    onManualSerialChange: fn(),
    error: null,
    result: null,
    isPending: false,
    onConfirm: fn(),
    onCreateJoinToken: fn(),
  },
});

export const ConfirmKnownSerial = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-known-serial')).toHaveTextContent('04a1b201');
    await expect(within(dialog).getByTestId('confirm-revoke-pki-btn')).toBeVisible();
  },
});

export const ConfirmUnknownSerialManual = meta.story({
  args: {
    node: {
      ...sampleNode,
      last_cert_serial_hex: '',
      last_cert_expires_at: null,
    },
    mtlsCert: {
      status: 'unavailable',
    },
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-serial-input')).toBeVisible();
  },
});

export const PostRevokeReenrollReady = meta.story({
  args: {
    result: {
      ok: true,
      node_id: sampleNode.id,
      serial_hex: '04a1b201',
      revoked_at: '2026-12-22T20:00:00Z',
      sessions_closed: 1,
    },
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-success-state')).toHaveTextContent('04a1b201');
    await expect(within(dialog).getByTestId('post-revoke-reenroll-btn')).toBeVisible();
  },
});

export const PostRevokeDirectNodeCliGuidance = meta.story({
  args: {
    node: {
      ...sampleNode,
      name: 'edge-direct-eu-01',
      connection_mode: 'direct',
    },
    result: {
      ok: true,
      node_id: sampleNode.id,
      serial_hex: '04a1b201',
      revoked_at: '2026-12-22T20:00:00Z',
      sessions_closed: 0,
    },
    onCreateJoinToken: undefined,
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-success-state')).toHaveTextContent(
      'waygated pki rotate-node --name edge-direct-eu-01',
    );
    await expect(within(dialog).queryByTestId('post-revoke-reenroll-btn')).toBeNull();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('confirm-revoke-pki-btn')).toHaveTextContent(
      /Отозвать сертификат/i,
    );
  },
});
