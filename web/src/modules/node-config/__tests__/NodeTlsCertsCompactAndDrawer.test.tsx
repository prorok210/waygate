import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Schemas } from '@/api/types';
import { NodeTlsCertsCompactRow, NodeTlsCertsDrawer } from '@/modules/node-config';
import { nodesApi } from '@/modules/nodes';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

function makeAcmeNode(overrides: Partial<Schemas['NodeDTO']> = {}): Schemas['NodeDTO'] {
  return makeNode({
    id: 7,
    name: 'edge-acme-07',
    core_type: 'singbox',
    core_config: {
      client_inbounds: [
        {
          tag: 'hy2-443',
          protocol: 'hysteria2',
          port: 443,
          tls_cert_source: 'managed_acme',
          tls_acme_challenge: 'dns01',
        },
      ],
    },
    ...overrides,
  });
}

describe('NodeTlsCertsCompactRow & NodeTlsCertsDrawer', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders nothing when ACME is not configured and shows pending-sync chip when ACME has 0 certs', async () => {
    const listSpy = vi.spyOn(nodesApi, 'listTlsCerts').mockResolvedValue({ items: [] });
    const nonAcmeNode = makeNode({ id: 5, core_config: { client_transport: 'xhttp' } });

    const first = renderWithProviders(<NodeTlsCertsCompactRow node={nonAcmeNode} onOpenDrawer={vi.fn()} />);
    const { unmount } = render(first.wrapper);
    expect(screen.queryByTestId('node-tls-certs-compact-row')).not.toBeInTheDocument();
    expect(listSpy).not.toHaveBeenCalled();
    unmount();

    const user = userEvent.setup({ delay: null });
    const onOpenDrawer = vi.fn();
    const second = renderWithProviders(
      <NodeTlsCertsCompactRow node={makeAcmeNode()} onOpenDrawer={onOpenDrawer} />,
    );
    render(second.wrapper);

    const pendingBtn = await screen.findByTestId('node-tls-certs-open-btn');
    await user.click(pendingBtn);
    expect(onOpenDrawer).toHaveBeenCalledTimes(1);
  });

  it('renders up to 2 cert chips with status indicators plus overflow menu and opens drawer on click', async () => {
    const user = userEvent.setup({ delay: null });
    const onOpenDrawer = vi.fn();
    const futureIso = new Date(Date.now() + 45 * 86400_000).toISOString();

    vi.spyOn(nodesApi, 'listTlsCerts').mockResolvedValue({
      items: [
        {
          id: 101,
          node_id: 7,
          domain: 'a.example.com',
          challenge_type: 'dns01',
          status: 'valid',
          not_after: futureIso,
          issuer: "Let's Encrypt",
          has_cert: true,
          created_at: '2026-06-01T00:00:00Z',
          updated_at: '2026-06-01T00:00:00Z',
        },
        {
          id: 102,
          node_id: 7,
          domain: 'b.example.com',
          challenge_type: 'dns01',
          status: 'error',
          last_error: 'NXDOMAIN',
          has_cert: false,
          created_at: '2026-06-01T00:00:00Z',
          updated_at: '2026-06-01T00:00:00Z',
        },
        {
          id: 103,
          node_id: 7,
          domain: 'c.example.com',
          challenge_type: 'tls_alpn01',
          status: 'expiring',
          not_after: futureIso,
          has_cert: true,
          created_at: '2026-06-01T00:00:00Z',
          updated_at: '2026-06-01T00:00:00Z',
        },
      ],
    });

    const { wrapper } = renderWithProviders(
      <NodeTlsCertsCompactRow node={makeAcmeNode()} onOpenDrawer={onOpenDrawer} />,
    );
    render(wrapper);

    const chip1 = await screen.findByTestId('node-tls-cert-chip-101');
    expect(chip1).toHaveTextContent('a.example.com');
    expect(chip1).toHaveTextContent(/\d+d/);

    const chip2 = screen.getByTestId('node-tls-cert-chip-102');
    expect(chip2).toHaveTextContent('b.example.com');
    expect(chip2).toHaveTextContent('Error');
    await user.click(chip2);
    expect(onOpenDrawer).toHaveBeenCalledTimes(1);

    // 3rd cert is tucked behind +1 overflow menu
    await user.click(screen.getByTestId('node-tls-certs-expand'));
    const overflowItem = await screen.findByRole('menuitem', { name: 'c.example.com' });
    await user.click(overflowItem);
    expect(onOpenDrawer).toHaveBeenCalledTimes(2);
  });

  it('mounts NodeTlsCertsCard inside NodeTlsCertsDrawer only when open', async () => {
    const listSpy = vi.spyOn(nodesApi, 'listTlsCerts').mockResolvedValue({
      items: [
        {
          id: 201,
          node_id: 7,
          domain: 'drawer.example.com',
          challenge_type: 'dns01',
          status: 'valid',
          not_after: '2026-12-31T00:00:00Z',
          issuer: "Let's Encrypt",
          has_cert: true,
          created_at: '2026-06-01T00:00:00Z',
          updated_at: '2026-06-01T00:00:00Z',
        },
      ],
    });

    const closed = renderWithProviders(
      <NodeTlsCertsDrawer open={false} onOpenChange={vi.fn()} node={makeAcmeNode()} />,
    );
    const { unmount } = render(closed.wrapper);
    expect(listSpy).not.toHaveBeenCalled();
    unmount();

    const opened = renderWithProviders(
      <NodeTlsCertsDrawer open onOpenChange={vi.fn()} node={makeAcmeNode()} />,
    );
    render(opened.wrapper);

    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('drawer.example.com')).toBeInTheDocument();
  });
});
