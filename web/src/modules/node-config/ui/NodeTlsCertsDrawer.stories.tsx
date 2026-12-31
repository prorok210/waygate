import { http, HttpResponse } from 'msw';
import { expect, fn, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { NodeTlsCertsCompactRow } from './NodeTlsCertsCompactRow';
import { NodeTlsCertsDrawer } from './NodeTlsCertsDrawer';

const acmeNode: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 5,
  name: 'edge-nl-05',
  core_type: 'singbox',
  core_config: {
    client_inbounds: [
      {
        tag: 'anytls-443',
        protocol: 'anytls',
        port: 443,
        tls_cert_source: 'managed_acme',
        tls_acme_challenge: 'dns01',
      },
    ],
  },
};

const futureIso = new Date(Date.now() + 62 * 86400_000).toISOString();
const expiringIso = new Date(Date.now() + 9 * 86400_000).toISOString();

const certs: Schemas['NodeTLSCertDTO'][] = [
  {
    id: 1,
    node_id: acmeNode.id,
    domain: 'edge-nl-05.example.com',
    challenge_type: 'dns01',
    status: 'valid',
    not_after: futureIso,
    issuer: "Let's Encrypt",
    has_cert: true,
    created_at: '2026-06-01T00:00:00Z',
    updated_at: '2026-06-01T00:00:00Z',
  },
  {
    id: 2,
    node_id: acmeNode.id,
    domain: 'alt-nl-05.example.com',
    challenge_type: 'tls_alpn01',
    status: 'expiring',
    not_after: expiringIso,
    issuer: "Let's Encrypt",
    has_cert: true,
    created_at: '2026-04-01T00:00:00Z',
    updated_at: '2026-06-01T00:00:00Z',
  },
];

const meta = preview.meta({
  title: 'Nodes/NodeTlsCertsDrawer',
  component: NodeTlsCertsDrawer,
  parameters: { layout: 'fullscreen', useMsw: true },
  beforeEach({ msw }) {
    msw.use(http.get(`/api/v1/nodes/${acmeNode.id}/tls-certs`, () => HttpResponse.json({ items: certs })));
  },
  args: {
    open: true,
    onOpenChange: fn(),
    node: acmeNode,
  },
});

export const OpenDrawer = meta.story({
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(await within(dialog).findByText('edge-nl-05.example.com')).toBeVisible();
    await expect(within(dialog).getByText(/30 days before expiry/i)).toBeVisible();
  },
});

export const CompactAssociationRow = meta.story({
  parameters: { layout: 'padded' },
  render: () => (
    <dl className="max-w-lg rounded-lg border border-line-hairline bg-surface p-5">
      <NodeTlsCertsCompactRow node={acmeNode} onOpenDrawer={fn()} />
    </dl>
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId('node-tls-cert-chip-1')).toBeVisible();
    await expect(canvas.getByTestId('node-tls-cert-chip-2')).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
