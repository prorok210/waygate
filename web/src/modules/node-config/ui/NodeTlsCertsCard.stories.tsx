import { http, HttpResponse } from 'msw';
import preview from '../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import type { Schemas } from '@/api/types';
import { NodeTlsCertsCard } from './NodeTlsCertsCard';

const baseNode: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  public_domain: 'edge.example.com',
  dns_provider_id: 2,
  core_config: {
    security_mode: 'tls',
    tls_cert_source: 'managed_acme',
    tls_acme_challenge: 'dns01',
    tls_sni: 'edge.example.com',
  },
};

const sampleCerts: Schemas['NodeTLSCertDTO'][] = [
  {
    id: 1,
    node_id: baseNode.id,
    domain: 'edge.example.com',
    challenge_type: 'dns01',
    dns_provider_id: 2,
    status: 'valid',
    not_before: '2026-06-01T00:00:00Z',
    not_after: '2026-08-30T00:00:00Z',
    issuer: "Let's Encrypt",
    fingerprint_sha256: '0123456789abcdef',
    has_cert: true,
    created_at: '2026-06-01T00:00:00Z',
    updated_at: '2026-06-01T00:00:00Z',
  },
  {
    id: 2,
    node_id: baseNode.id,
    domain: 'ws.example.com',
    challenge_type: 'tls_alpn01',
    status: 'expiring',
    not_before: '2026-03-10T00:00:00Z',
    not_after: '2026-06-20T00:00:00Z',
    issuer: "Let's Encrypt",
    fingerprint_sha256: 'fedcba9876543210',
    has_cert: true,
    created_at: '2026-03-10T00:00:00Z',
    updated_at: '2026-06-01T00:00:00Z',
  },
];

const meta = preview.meta({
  title: 'Nodes/NodeTlsCertsCard',
  component: NodeTlsCertsCard,
  parameters: { layout: 'padded', useMsw: true },
  args: {
    node: baseNode,
    coreConfig: baseNode.core_config,
  },
});

export const ValidAndExpiring = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get(`/api/v1/nodes/${baseNode.id}/tls-certs`, () => HttpResponse.json({ items: sampleCerts })),
      http.post(`/api/v1/nodes/${baseNode.id}/tls-certs/:certId/renew`, ({ params }) =>
        HttpResponse.json({
          ...sampleCerts[0]!,
          id: Number(params.certId),
          status: 'valid',
          not_after: '2026-09-15T00:00:00Z',
        }),
      ),
    );
  },
});

export const PendingAndError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get(`/api/v1/nodes/${baseNode.id}/tls-certs`, () =>
        HttpResponse.json({
          items: [
            {
              id: 3,
              node_id: baseNode.id,
              domain: 'pending.example.com',
              challenge_type: 'dns01',
              status: 'pending',
              has_cert: false,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
            {
              id: 4,
              node_id: baseNode.id,
              domain: 'broken.example.com',
              challenge_type: 'tls_alpn01',
              status: 'error',
              last_error: 'TLS-ALPN-01 listener bind failed on port 443: address already in use',
              has_cert: false,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
          ],
        }),
      ),
    );
  },
});

export const PendingConfigOnly = meta.story({
  beforeEach({ msw }) {
    msw.use(http.get(`/api/v1/nodes/${baseNode.id}/tls-certs`, () => HttpResponse.json({ items: [] })));
  },
});

export const LongDomainAndErrorMobile = meta.story({
  globals: { viewport: { value: 'mobile390', isRotated: false } },
  beforeEach({ msw }) {
    msw.use(
      http.get(`/api/v1/nodes/${baseNode.id}/tls-certs`, () =>
        HttpResponse.json({
          items: [
            {
              id: 5,
              node_id: baseNode.id,
              domain: 'very-long-subdomain-edge-node-01-frankfurt-cluster.example.com',
              challenge_type: 'dns01',
              status: 'error',
              not_after: '2026-07-01T00:00:00Z',
              issuer: "Let's Encrypt Authority X3",
              last_error:
                'ACME DNS-01 propagation timed out waiting for TXT _acme-challenge.very-long-subdomain-edge-node-01-frankfurt-cluster.example.com across authoritative resolvers',
              has_cert: true,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
          ],
        }),
      ),
    );
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  beforeEach({ msw }) {
    msw.use(
      http.get(`/api/v1/nodes/${baseNode.id}/tls-certs`, () => HttpResponse.json({ items: sampleCerts })),
    );
  },
});
