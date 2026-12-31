import { beforeEach, describe, expect, it, vi } from 'vitest';
import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Schemas } from '@/api/types';
import { ToastProvider } from '@/common/ui';
import { I18nProvider } from '@/i18n';
import { AuthProvider } from '@/modules/auth';
import { chainsApi } from '@/modules/chains';
import { SSEProvider } from '@/modules/live';
import { mirrorsApi } from '@/modules/mirrors';
import { NodePkiRevokeDialog, nodesApi } from '@/modules/nodes';
import { normalizeManualCertSerialHex } from '../hooks/useNodePkiRevoke';
import { metricsApi } from '@/modules/overview';
import { providersApi } from '@/modules/providers';
import { NodeDetailPage } from '@/pages/NodeDetailPage';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { SAMPLE_CORES, createTestQueryClient, makeNode, makeNodeDetail } from '@/test/nodeTestHelpers';

function renderNodeDetailWithAdmin(admin: Schemas['AdminIdentity']) {
  const queryClient = createTestQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <I18nProvider initialLang="en">
        <AuthProvider skipInitialBoot initialAdmin={admin}>
          <SSEProvider enabled={false}>
            <ToastProvider>
              <TestMemoryRouter
                initialEntries={['/nodes/1']}
                routes={[
                  { path: '/nodes/:id', element: <NodeDetailPage /> },
                  { path: '*', element: <NodeDetailPage /> },
                ]}
              />
            </ToastProvider>
          </SSEProvider>
        </AuthProvider>
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe('Node PKI revocation & re-enroll UI', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(providersApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(providersApi, 'catalog').mockResolvedValue({ items: [] });
    vi.spyOn(mirrorsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({ items: [] });
    vi.spyOn(nodesApi, 'listCores').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(nodesApi, 'getCoreInstallStatus').mockResolvedValue({ state: 'idle', progress_pct: 0 });
    vi.spyOn(nodesApi, 'hostinfo').mockRejectedValue(new Error('offline'));
    vi.spyOn(metricsApi, 'timeseries').mockResolvedValue({ node_id: 1, range: '24h', points: [] });
    vi.spyOn(nodesApi, 'listJoinTokens').mockResolvedValue({
      tunnel_enabled: true,
      server_url: 'tls://ctrl.example.com:9443',
      ca_sha256: 'a'.repeat(64),
      total: 0,
      items: [],
    });
  });

  it('shows active cert serial/expiry and Owner-only Revoke certificate flow leading directly to Re-enroll join token dialog', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          id: 1,
          name: 'rev-offline-01',
          connection_mode: 'reverse',
          last_cert_serial_hex: '04a1b201',
          last_cert_expires_at: '2027-06-01T00:00:00Z',
          tunnel: { connected: false, transport: 'mtls', uptime_sec: 0 },
        }),
        mtls_cert: {
          status: 'valid',
          days_left: 180,
          serial: '04a1b201',
          not_after: '2027-06-01T00:00:00Z',
          subject_cn: 'rev-offline-01',
        },
      }),
    );

    const revokeSpy = vi.spyOn(nodesApi, 'revokePkiCert').mockResolvedValue({
      ok: true,
      node_id: 1,
      serial_hex: '04a1b201',
      revoked_at: '2026-12-22T20:00:00Z',
      sessions_closed: 0,
    });
    const joinTokenSpy = vi.spyOn(nodesApi, 'createJoinToken').mockResolvedValue({
      id: 42,
      token: 'wgj_reenroll_example_token',
      node_name: '',
      tunnel_enabled: true,
      server_url: 'tls://ctrl.example.com:9443',
      ca_sha256: 'a'.repeat(64),
      join_command: 'WAYGATE_JOIN_TOKEN=wgj_reenroll_example_token sh install-agent.sh',
      manual_join_command: 'waygate-agent join --server tls://ctrl.example.com:9443',
      created_at: '2026-12-22T20:00:00Z',
      expires_at: '2026-12-22T20:15:00Z',
    });

    renderNodeDetailWithAdmin({ id: 1, username: 'owner', role: 'owner', totp_enabled: false });

    const certMeta = await screen.findByTestId('node-cert-meta');
    expect(certMeta).toHaveTextContent('2027-06-01');
    expect(certMeta).toHaveAttribute('title', expect.stringContaining('04a1b201'));

    await user.click(screen.getByTestId('node-more-actions-btn'));
    await user.click(await screen.findByRole('menuitem', { name: 'Revoke Agent mTLS Cert' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('revoke-pki-known-serial')).toHaveTextContent('04a1b201');
    await user.type(within(dialog).getByTestId('revoke-pki-reason-input'), 'key rotation');
    await user.click(within(dialog).getByTestId('confirm-revoke-pki-btn'));

    await waitFor(() => expect(revokeSpy).toHaveBeenCalledWith(1, { reason: 'key rotation' }));

    expect(await within(dialog).findByTestId('revoke-pki-success-state')).toHaveTextContent('04a1b201');
    expect(within(dialog).getByText(/delete or rename the revoked node first/i)).toBeInTheDocument();
    const reenrollBtn = await within(dialog).findByTestId('post-revoke-reenroll-btn');
    await user.click(reenrollBtn);

    await waitFor(() =>
      expect(joinTokenSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          enabled: true,
          ttl_minutes: 15,
        }),
      ),
    );
    expect(joinTokenSpy.mock.calls[0]?.[0]?.node_name).toBeUndefined();
    expect(await screen.findByText(/Node Join Command/i)).toBeInTheDocument();
  });

  it('shows CLI rotate-node guidance in <code> and hides the reverse join-token CTA for direct nodes', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          id: 1,
          name: 'direct-edge-01',
          connection_mode: 'direct',
          last_cert_serial_hex: '09cafe01',
          last_cert_expires_at: '2027-06-01T00:00:00Z',
        }),
        mtls_cert: {
          status: 'valid',
          days_left: 180,
          serial: '09cafe01',
          not_after: '2027-06-01T00:00:00Z',
          subject_cn: 'direct-edge-01',
        },
      }),
    );
    vi.spyOn(nodesApi, 'revokePkiCert').mockResolvedValue({
      ok: true,
      node_id: 1,
      serial_hex: '9cafe01',
      revoked_at: '2026-12-22T20:00:00Z',
      sessions_closed: 0,
    });

    renderNodeDetailWithAdmin({ id: 1, username: 'owner', role: 'owner', totp_enabled: false });

    await user.click(await screen.findByTestId('node-more-actions-btn'));
    await user.click(await screen.findByRole('menuitem', { name: 'Revoke Agent mTLS Cert' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByTestId('confirm-revoke-pki-btn'));

    const successState = await within(dialog).findByTestId('revoke-pki-success-state');
    expect(within(successState).queryByText(/`/)).not.toBeInTheDocument();
    const codeBlock = successState.querySelector('code');
    expect(codeBlock).not.toBeNull();
    expect(codeBlock).toHaveTextContent('waygated pki rotate-node --name direct-edge-01');
    expect(within(dialog).queryByTestId('post-revoke-reenroll-btn')).not.toBeInTheDocument();
  });

  it('normalizes colon- and hyphen-delimited manual hex serials before submitting revoke', async () => {
    expect(normalizeManualCertSerialHex('04:A1:B2:01')).toBe('4a1b201');
    expect(normalizeManualCertSerialHex('0x00-04-a1-b2-01')).toBe('4a1b201');
    expect(normalizeManualCertSerialHex('00:00')).toBe('');

    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          id: 1,
          name: 'rev-no-serial-01',
          connection_mode: 'reverse',
          last_cert_serial_hex: '',
          last_cert_expires_at: null,
        }),
        mtls_cert: { status: 'unavailable' },
      }),
    );
    const revokeSpy = vi.spyOn(nodesApi, 'revokePkiCert').mockResolvedValue({
      ok: true,
      node_id: 1,
      serial_hex: '4a1b201',
      revoked_at: '2026-12-22T20:00:00Z',
      sessions_closed: 0,
    });

    renderNodeDetailWithAdmin({ id: 1, username: 'owner', role: 'owner', totp_enabled: false });

    await user.click(await screen.findByTestId('node-more-actions-btn'));
    await user.click(await screen.findByRole('menuitem', { name: 'Revoke Agent mTLS Cert' }));
    const dialog = await screen.findByRole('dialog');
    const serialInput = within(dialog).getByTestId('revoke-pki-serial-input');
    await user.type(serialInput, '04:A1:B2:01');
    await user.click(within(dialog).getByTestId('confirm-revoke-pki-btn'));

    await waitFor(() => expect(revokeSpy).toHaveBeenCalledWith(1, { serial_hex: '4a1b201' }));
  });

  it('hides the Revoke certificate action for non-Owner roles (operator and viewer)', async () => {
    const user = userEvent.setup({ delay: null });
    vi.spyOn(nodesApi, 'detail').mockResolvedValue(
      makeNodeDetail({
        node: makeNode({
          last_cert_serial_hex: '04a1b202',
          last_cert_expires_at: '2027-06-01T00:00:00Z',
        }),
      }),
    );

    const { unmount } = renderNodeDetailWithAdmin({
      id: 2,
      username: 'ops',
      role: 'operator',
      totp_enabled: false,
    });
    expect(await screen.findByTestId('node-cert-meta')).toHaveAttribute(
      'title',
      expect.stringContaining('04a1b202'),
    );
    await user.click(screen.getByTestId('node-more-actions-btn'));
    expect(await screen.findByRole('menuitem', { name: 'Delete Node' })).toBeInTheDocument();
    expect(screen.queryByRole('menuitem', { name: 'Revoke Agent mTLS Cert' })).not.toBeInTheDocument();
    unmount();

    renderNodeDetailWithAdmin({ id: 3, username: 'viewer', role: 'viewer', totp_enabled: false });
    expect(await screen.findByTestId('node-cert-meta')).toHaveAttribute(
      'title',
      expect.stringContaining('04a1b202'),
    );
    expect(screen.queryByTestId('node-more-actions-btn')).not.toBeInTheDocument();
    expect(screen.queryByRole('menuitem', { name: 'Revoke Agent mTLS Cert' })).not.toBeInTheDocument();
  });

  it('shows manual serial input when neither live mtls_cert nor persisted last_cert_serial_hex is present', async () => {
    const user = userEvent.setup({ delay: null });
    const onManualSerialChange = vi.fn();
    const onConfirm = vi.fn();

    render(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodePkiRevokeDialog
            open
            onOpenChange={vi.fn()}
            node={makeNode({ last_cert_serial_hex: '', last_cert_expires_at: null })}
            mtlsCert={{ status: 'unavailable' }}
            reason=""
            onReasonChange={vi.fn()}
            manualSerial="04ff01"
            onManualSerialChange={onManualSerialChange}
            error={null}
            result={null}
            isPending={false}
            onConfirm={onConfirm}
          />
        </ToastProvider>
      </I18nProvider>,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('revoke-pki-serial-input')).toHaveValue('04ff01');
    await user.click(within(dialog).getByTestId('confirm-revoke-pki-btn'));
    expect(onConfirm).toHaveBeenCalledWith(false);
  });
});
