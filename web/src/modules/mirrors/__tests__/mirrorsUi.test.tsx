import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import type { NodeDTO } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { server, startServerMocks } from '@/app/mocks/node';
import { renderWithProviders } from '@/test/testUtils';
import { MirrorsSettingsTab } from '../ui/MirrorsSettingsTab';
import { NodeMirrorsCard } from '../ui/NodeMirrorsCard';

const REVERSE_NODE: NodeDTO = {
  ...MOCK_NODES[3]!,
  connection_mode: 'reverse',
  tunnel: {
    connected: true,
    transport: 'mtls',
    remote_addr: '198.51.100.84:51234',
    uptime_sec: 1200,
  },
};

const DIRECT_NODE: NodeDTO = {
  ...MOCK_NODES[0]!,
  connection_mode: 'direct',
};

const MIXED_NODES: NodeDTO[] = [DIRECT_NODE, REVERSE_NODE];

describe('Mirrors UI flows (MSW)', () => {
  beforeAll(() => {
    startServerMocks();
  });

  afterEach(() => {
    server.resetHandlers();
  });

  afterAll(() => {
    server.close();
  });

  it('lists, filters, runs preflight, creates, checks, disables, edits, and deletes managed mirrors', async () => {
    const user = userEvent.setup();
    renderWithProviders(<MirrorsSettingsTab nodes={MIXED_NODES} />, {
      route: '/',
      routes: [
        { path: '/nodes/$id', element: <div>Node detail</div> },
        { path: '/subscriptions', element: <div>Subscriptions</div> },
      ],
    });

    const table = await screen.findByRole('table');
    expect(within(table).getByText('https://sub-fi.example.com:2096')).toBeInTheDocument();
    expect(within(table).getByText('https://backup-fi.example.com:8443')).toBeInTheDocument();

    // Filter by domain
    const searchInput = screen.getByPlaceholderText('Filter by domain or node…');
    await user.type(searchInput, 'backup-fi');
    expect(within(table).queryByText('https://sub-fi.example.com:2096')).not.toBeInTheDocument();
    expect(within(table).getByText('https://backup-fi.example.com:8443')).toBeInTheDocument();
    await user.clear(searchInput);
    expect(await within(table).findByText('https://sub-fi.example.com:2096')).toBeInTheDocument();

    // Run manual healthcheck on row 2
    const checkButtons = within(table).getAllByRole('button', { name: 'Check' });
    await user.click(checkButtons[1]!);
    expect(await screen.findByText(/Healthcheck completed/i)).toBeInTheDocument();

    // Open create drawer
    await user.click(screen.getByTestId('add-mirror-button'));
    const domainInput = screen.getByLabelText(/^Domain/i);
    const portInput = screen.getByLabelText(/HTTPS Port/i);

    // Invalid form triggers inline validation errors
    await user.click(screen.getByTestId('mirror-submit-button'));
    expect(screen.getByText('Domain name is required.')).toBeInTheDocument();
    expect(screen.getByText('Certificate PEM is required.')).toBeInTheDocument();

    // Preflight warning/error on privileged port 443
    await user.type(domainInput, 'new-edge.example.com');
    await user.clear(portInput);
    await user.type(portInput, '443');
    await user.click(screen.getByTestId('mirror-preflight-button'));

    const preflightBox = await screen.findByTestId('mirror-preflight-result');
    expect(within(preflightBox).getByText('Preflight reported blocking issues')).toBeInTheDocument();
    expect(within(preflightBox).getByText(/Unprivileged user/i)).toBeInTheDocument();

    // Preflight passes on unprivileged port 8443
    await user.clear(portInput);
    await user.type(portInput, '8443');
    await user.click(screen.getByTestId('mirror-preflight-button'));
    await waitFor(() => {
      expect(screen.getByTestId('mirror-preflight-result')).toHaveTextContent(
        'Preflight passed — ready to deploy',
      );
    });
    expect(screen.getByText('Resolved IPs: 198.51.100.84')).toBeInTheDocument();

    // Create new mirror
    await user.type(screen.getByLabelText(/Certificate PEM/i), 'TEST-CERT-BLOCK');
    await user.type(screen.getByLabelText(/Private Key PEM/i), 'TEST-KEY-BLOCK');
    await user.click(screen.getByTestId('mirror-submit-button'));

    expect(await within(table).findByText('https://new-edge.example.com:8443')).toBeInTheDocument();

    // Open action menu on row 1 to edit without replacing cert
    const moreBtn = within(table).getByRole('button', {
      name: 'Mirror actions for sub-fi.example.com',
    });
    await user.click(moreBtn);
    await user.click(await screen.findByRole('menuitem', { name: 'Edit' }));

    expect(
      screen.getByText('Existing encrypted certificate & private key are stored on server.'),
    ).toBeInTheDocument();
    const editDomain = screen.getByLabelText(/^Domain/i);
    await user.clear(editDomain);
    await user.type(editDomain, 'sub-fi-v2.example.com');
    await user.click(screen.getByTestId('mirror-submit-button'));
    expect(await within(table).findByText('https://sub-fi-v2.example.com:2096')).toBeInTheDocument();

    // Toggle disabled + delete created mirror
    await user.click(within(table).getByRole('button', { name: 'Mirror actions for new-edge.example.com' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Disable' }));
    expect(await screen.findByText('Mirror disabled')).toBeInTheDocument();

    await user.click(within(table).getByRole('button', { name: 'Mirror actions for new-edge.example.com' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }));
    const confirmDialog = await screen.findByRole('alertdialog');
    await user.click(within(confirmDialog).getByRole('button', { name: 'Delete Mirror' }));
    await waitFor(() => {
      expect(within(table).queryByText('https://new-edge.example.com:8443')).not.toBeInTheDocument();
    });
  });

  it('renders NodeMirrorsCard differentially for reverse vs direct nodes', async () => {
    const user = userEvent.setup();
    const { rerender } = renderWithProviders(
      <NodeMirrorsCard node={REVERSE_NODE} mirrors={[]} loading={false} error={null} onRetry={() => {}} />,
      {
        route: '/',
        routes: [{ path: '/subscriptions', element: <div>Subscriptions</div> }],
      },
    );

    expect(screen.getByText('No mirrors deployed on this node yet.')).toBeInTheDocument();
    const deployBtn = screen.getByTestId('deploy-mirror-on-node-button');
    await user.click(deployBtn);
    expect(await screen.findByRole('heading', { name: 'Deploy Subscription Mirror' })).toBeInTheDocument();

    rerender(
      <NodeMirrorsCard node={DIRECT_NODE} mirrors={[]} loading={false} error={null} onRetry={() => {}} />,
    );
    expect(screen.queryByTestId('deploy-mirror-on-node-button')).not.toBeInTheDocument();
    expect(screen.getByText(/direct mTLS mode without an outbound yamux tunnel/i)).toBeInTheDocument();
  });
});
