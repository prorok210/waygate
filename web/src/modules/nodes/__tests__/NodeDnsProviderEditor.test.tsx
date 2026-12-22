import { useState } from 'react';
import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Schemas } from '@/api/types';
import { NodeDnsProviderEditor } from '../ui/NodeDnsProviderEditor';
import { renderWithProviders } from '@/test/nodeTestHelpers';

const ZONES: Schemas['ProviderZoneDTO'][] = [
  { id: 'z-1', name: 'example.com', status: 'active' },
  { id: 'z-2', name: 'example.net', status: 'active' },
];

const CF_PROVIDER: Schemas['ProviderDTO'] = {
  id: 8,
  name: 'cf-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token'],
  public_config: { zone_id: 'z-1' },
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

const CF_DESCRIPTOR: Schemas['ProviderDescriptorDTO'] = {
  kind: 'cloudflare',
  display_name: 'Cloudflare DNS',
  category: 'dns',
  source: 'builtin',
  description: 'Cloudflare DNS',
  capabilities: {
    can_manage_dns: true,
    can_manage_txt: true,
  },
  fields: [],
  node_fields: [
    {
      key: 'proxied',
      label: 'Proxied',
      type: 'select',
      required: false,
      secret: false,
      options: ['false', 'true'],
    },
  ],
};

function Harness({
  provider = CF_PROVIDER,
  descriptor = CF_DESCRIPTOR,
  initialEntries = {},
  publicDomain = '',
}: {
  provider?: Schemas['ProviderDTO'];
  descriptor?: Schemas['ProviderDescriptorDTO'];
  initialEntries?: Record<string, string>;
  publicDomain?: string;
}) {
  const [entries, setEntries] = useState<Record<string, string>>(initialEntries);
  return (
    <div>
      <NodeDnsProviderEditor
        idPrefix="test-dns"
        provider={provider}
        descriptor={descriptor}
        zones={ZONES}
        loadingZones={false}
        refreshingZones={false}
        zonesError={null}
        entries={entries}
        publicDomain={publicDomain}
        onRefreshZones={() => {}}
        onChange={(next) => setEntries(next)}
      />
      <output data-testid="record-name-out">{entries.record_name ?? ''}</output>
    </div>
  );
}

describe('NodeDnsProviderEditor', () => {
  it('supports typing multi-label subdomains with dots keystroke-by-keystroke', async () => {
    const user = userEvent.setup({ delay: null });
    const { wrapper } = renderWithProviders(<Harness />);
    render(wrapper);

    const input = screen.getByLabelText('Subdomain');
    await user.type(input, 'eu.edge-01');

    expect(input).toHaveValue('eu.edge-01');
    expect(screen.getByTestId('record-name-out')).toHaveTextContent('eu.edge-01.example.com');
  });

  it('allows clearing the subdomain even when immutable node publicDomain is provided', async () => {
    const user = userEvent.setup({ delay: null });
    const { wrapper } = renderWithProviders(<Harness publicDomain="core-de-02.example.com" />);
    render(wrapper);

    const input = screen.getByLabelText('Subdomain');
    expect(input).toHaveValue('core-de-02');

    await user.clear(input);
    await user.tab();

    expect(input).toHaveValue('');
    expect(screen.getByTestId('record-name-out')).toHaveTextContent(/^$/);
  });

  it('hides Cloudflare Proxied toggle for non-Cloudflare DNS providers without proxied field', async () => {
    const user = userEvent.setup({ delay: null });
    const customProv: Schemas['ProviderDTO'] = {
      ...CF_PROVIDER,
      id: 9,
      name: 'custom-dns',
      kind: 'powerdns',
    };
    const customDesc: Schemas['ProviderDescriptorDTO'] = {
      ...CF_DESCRIPTOR,
      kind: 'powerdns',
      display_name: 'PowerDNS',
      source: 'builtin',
      node_fields: [],
    };
    const { wrapper } = renderWithProviders(<Harness provider={customProv} descriptor={customDesc} />);
    render(wrapper);

    await user.click(screen.getByRole('button', { name: /Advanced DNS options/i }));
    expect(screen.getByLabelText('TTL')).toBeInTheDocument();
    expect(screen.queryByRole('switch', { name: /Cloudflare Proxied/i })).not.toBeInTheDocument();
  });

  it('preserves inherited publicDomain record_name when toggling Proxied and avoids fabricating apex for unrelated publicDomain', async () => {
    const user = userEvent.setup({ delay: null });
    const { wrapper } = renderWithProviders(<Harness publicDomain="edge.example.com" />);
    const { unmount } = render(wrapper);

    await user.click(screen.getByRole('button', { name: /Advanced DNS options/i }));
    await user.click(screen.getByRole('switch', { name: /Cloudflare Proxied/i }));

    expect(screen.getByLabelText('Subdomain')).toHaveValue('edge');
    expect(screen.getByTestId('record-name-out')).toHaveTextContent('edge.example.com');
    unmount();

    const { wrapper: unrelatedWrapper } = renderWithProviders(<Harness publicDomain="other.example.org" />);
    render(unrelatedWrapper);

    await user.click(screen.getByLabelText('DNS Zone'));
    await user.click(await screen.findByRole('option', { name: /example\.net/i }));
    expect(screen.getByTestId('record-name-out')).toHaveTextContent(/^$/);
  });
});
