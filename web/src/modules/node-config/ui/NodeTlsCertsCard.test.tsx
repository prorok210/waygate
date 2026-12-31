import { afterEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import type { Schemas } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { nodesApi } from '@/modules/nodes';
import { NodeTlsCertsCard } from './NodeTlsCertsCard';

const tlsNode: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  public_domain: 'edge.example.com',
  core_config: {
    security_mode: 'tls',
    tls_cert_source: 'managed_acme',
    tls_acme_challenge: 'dns01',
    tls_sni: 'edge.example.com',
  },
};

describe('NodeTlsCertsCard', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders auto-renew note, guards manual renew with ConfirmDialog, and handles success and failure', async () => {
    const initialCert: Schemas['NodeTLSCertDTO'] = {
      id: 11,
      node_id: tlsNode.id,
      domain: 'edge.example.com',
      challenge_type: 'dns01',
      status: 'expiring',
      not_after: '2026-07-01T00:00:00Z',
      issuer: "Let's Encrypt",
      last_error: 'transient timeout',
      has_cert: true,
      created_at: '2026-06-01T00:00:00Z',
      updated_at: '2026-06-01T00:00:00Z',
    };
    let current = initialCert;
    let failNextRenew = false;

    vi.spyOn(nodesApi, 'listTlsCerts').mockImplementation(async () => ({ items: [current] }));
    const renewSpy = vi.spyOn(nodesApi, 'renewTlsCert').mockImplementation(async () => {
      if (failNextRenew) {
        throw new Error('DNS propagation failed');
      }
      current = {
        ...current,
        status: 'valid',
        last_error: '',
        not_after: '2026-09-30T00:00:00Z',
      };
      return current;
    });

    renderWithProviders(<NodeTlsCertsCard node={tlsNode} coreConfig={tlsNode.core_config} />);

    expect(await screen.findByText('edge.example.com')).toBeInTheDocument();
    expect(screen.getByText(/renew automatically 30 days before expiry/i)).toBeInTheDocument();
    expect(screen.getByText('DNS-01')).toBeInTheDocument();
    expect(screen.getByTestId('node-tls-cert-error-11')).toHaveTextContent('transient timeout');

    const user = userEvent.setup({ delay: null });
    const renewBtn = screen.getByTestId('node-tls-cert-renew-11');
    expect(renewBtn).toHaveTextContent('Renew now');

    // Clicking opens ConfirmDialog without calling API immediately
    await user.click(renewBtn);
    const cancelDialog = await screen.findByRole('alertdialog');
    expect(within(cancelDialog).getByText(/drops active client connections/i)).toBeInTheDocument();
    await user.click(within(cancelDialog).getByRole('button', { name: 'Cancel' }));
    expect(renewSpy).not.toHaveBeenCalled();

    // Confirming triggers renewTlsCert and transitions to valid ("Force reissue")
    await user.click(renewBtn);
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Renew & Restart Core' }));

    await waitFor(() => {
      expect(screen.queryByTestId('node-tls-cert-error-11')).not.toBeInTheDocument();
    });
    expect(renewSpy).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId('node-tls-cert-renew-11')).toHaveTextContent('Force reissue');

    // Force reissue also requires confirmation and surfaces API failures inline
    failNextRenew = true;
    await user.click(screen.getByTestId('node-tls-cert-renew-11'));
    const forceDialog = await screen.findByRole('alertdialog');
    await user.click(within(forceDialog).getByRole('button', { name: 'Reissue & Restart Core' }));
    expect(await screen.findByText(/DNS propagation failed/i)).toBeInTheDocument();
  });

  it('renders for sing-box nodes whose hysteria2 inbound omits security_mode', async () => {
    const singboxNode: Schemas['NodeDTO'] = {
      ...MOCK_NODES[0]!,
      id: 22,
      core_type: 'singbox',
      public_domain: 'hy2.example.com',
      core_config: {
        client_inbounds: [
          {
            tag: 'hy2-443',
            protocol: 'hysteria2',
            port: 443,
            tls_cert_source: 'managed_acme',
            tls_acme_challenge: 'tls_alpn01',
          },
        ],
      },
      client_inbounds: [],
    };
    vi.spyOn(nodesApi, 'listTlsCerts').mockResolvedValue({
      items: [
        {
          id: 22,
          node_id: 22,
          domain: 'hy2.example.com',
          challenge_type: 'tls_alpn01',
          status: 'valid',
          not_after: '2026-09-30T00:00:00Z',
          issuer: "Let's Encrypt",
          has_cert: true,
          created_at: '2026-06-01T00:00:00Z',
          updated_at: '2026-06-01T00:00:00Z',
        },
      ],
    });

    renderWithProviders(<NodeTlsCertsCard node={singboxNode} coreConfig={singboxNode.core_config} />);
    expect(await screen.findByText('hy2.example.com')).toBeInTheDocument();
    expect(screen.getByText('TLS-ALPN-01')).toBeInTheDocument();
  });
});
