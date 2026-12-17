import { afterEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import type { NodeDTO, NodeTLSCertDTO } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { nodesApi } from '../api/nodes.queries';
import { NodeTlsCertsCard } from './NodeTlsCertsCard';

const tlsNode: NodeDTO = {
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

  it('renders cert statuses and handles manual renew success and failure', async () => {
    const initialCert: NodeTLSCertDTO = {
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
    vi.spyOn(nodesApi, 'renewTlsCert').mockImplementation(async () => {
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
    expect(screen.getByText('DNS-01')).toBeInTheDocument();
    expect(screen.getByTestId('node-tls-cert-error-11')).toHaveTextContent('transient timeout');

    const user = userEvent.setup();
    await user.click(screen.getByTestId('node-tls-cert-renew-11'));

    await waitFor(() => {
      expect(screen.queryByTestId('node-tls-cert-error-11')).not.toBeInTheDocument();
    });

    failNextRenew = true;
    await user.click(screen.getByTestId('node-tls-cert-renew-11'));
    expect(await screen.findByText(/DNS propagation failed/i)).toBeInTheDocument();
  });
});
