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
      node_name: 'rev-offline-01',
      tunnel_enabled: true,
      server_url: 'tls://ctrl.example.com:9443',
      ca_sha256: 'a'.repeat(64),
      join_command: 'WAYGATE_JOIN_TOKEN=wgj_reenroll_example_token sh install-agent.sh',
      manual_join_command: 'waygate-agent join --server tls://ctrl.example.com:9443',
      created_at: '2026-12-22T20:00:00Z',
      expires_at: '2026-12-22T20:15:00Z',
    });

    renderNodeDetailWithAdmin({ id: 1, username: 'owner', role: 'owner', totp_enabled: false });

    expect(await screen.findByTestId('node-cert-meta')).toHaveTextContent('04a1b201');
    const revokeBtn = await screen.findByTestId('node-revoke-cert-btn');
    await user.click(revokeBtn);

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('revoke-pki-known-serial')).toHaveTextContent('04a1b201');
    await user.type(within(dialog).getByTestId('revoke-pki-reason-input'), 'key rotation');
    await user.click(within(dialog).getByTestId('confirm-revoke-pki-btn'));

    await waitFor(() => expect(revokeSpy).toHaveBeenCalledWith(1, { reason: 'key rotation' }));

    expect(await within(dialog).findByTestId('revoke-pki-success-state')).toHaveTextContent('04a1b201');
    const reenrollBtn = await within(dialog).findByTestId('post-revoke-reenroll-btn');
    await user.click(reenrollBtn);

    await waitFor(() =>
      expect(joinTokenSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          node_name: 'rev-offline-01',
          enabled: true,
          ttl_minutes: 15,
        }),
      ),
    );
    expect(await screen.findByText(/Node Join Command/i)).toBeInTheDocument();
  });

  it('hides the Revoke certificate action for non-Owner roles (operator and viewer)', async () => {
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
    expect(await screen.findByTestId('node-cert-meta')).toHaveTextContent('04a1b202');
    expect(screen.queryByTestId('node-revoke-cert-btn')).not.toBeInTheDocument();
    unmount();

    renderNodeDetailWithAdmin({ id: 3, username: 'viewer', role: 'viewer', totp_enabled: false });
    expect(await screen.findByTestId('node-cert-meta')).toHaveTextContent('04a1b202');
    expect(screen.queryByTestId('node-revoke-cert-btn')).not.toBeInTheDocument();
  });

  it('shows manual serial input when neither live mtls_cert nor persisted last_cert_serial_hex is present', async () => {
    const user = userEvent.setup({ delay: null });
    const onManualSerialChange = vi.fn();
    const onConfirm = vi.fn();

    render(
      <I18nProvider initialLang="en">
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
      </I18nProvider>,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByTestId('revoke-pki-serial-input')).toHaveValue('04ff01');
    await user.click(within(dialog).getByTestId('confirm-revoke-pki-btn'));
    expect(onConfirm).toHaveBeenCalledWith(false);
  });
});
