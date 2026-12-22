import { useState } from 'react';
import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MOCK_NODES, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import { MOCK_CLOUDFLARE_ZONES } from '@/app/mocks/fixturesProviders';
import type { Schemas } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { createEmptyInboundDraft, type XrayClientInboundDraft } from '../../model/clientInboundsModel';
import { XrayTlsCertSourceFields } from './XrayTlsCertSourceFields';

const BASE_DRAFT: XrayClientInboundDraft = {
  ...createEmptyInboundDraft(8443),
  tag: 'primary',
  security_mode: 'tls',
  tls_cert_source: 'managed_acme',
  tls_acme_challenge: 'dns01',
};

function Harness({ node, withZones = true }: { node: Schemas['NodeDTO']; withZones?: boolean }) {
  const [draft, setDraft] = useState<XrayClientInboundDraft>(BASE_DRAFT);
  return (
    <div>
      <XrayTlsCertSourceFields
        idPrefix="test"
        isPrimary
        draft={draft}
        errors={{}}
        node={node}
        dnsProvider={node.dns_provider_id ? MOCK_PROVIDERS[1] : undefined}
        dnsZones={withZones ? MOCK_CLOUDFLARE_ZONES : []}
        coreConfig={{}}
        onChange={(updater) => setDraft(updater)}
      />
      <output data-testid="tls-sni-out">{draft.tls_sni}</output>
    </div>
  );
}

describe('XrayTlsCertSourceFields', () => {
  it('preserves dots while typing multi-label subdomains in the zone picker and hides dot on mobile', async () => {
    const user = userEvent.setup({ delay: null });
    const boundNode: Schemas['NodeDTO'] = {
      ...MOCK_NODES[0]!,
      public_domain: '',
      dns_provider_id: 2,
    };

    renderWithProviders(<Harness node={boundNode} />);

    const input = screen.getByRole('textbox', { name: /Certificate Domain/i });
    await user.type(input, 'eu.node');

    expect(input).toHaveValue('eu.node');
    expect(screen.getByTestId('tls-sni-out')).toHaveTextContent('eu.node.example.com');

    const picker = screen.getByTestId('xray-inbound-tls-acme-zone-picker');
    const dot = picker.querySelector('span[aria-hidden="true"]');
    expect(dot).not.toBeNull();
    expect(dot?.className).toContain('hidden');
    expect(dot?.className).toContain('sm:inline');
  });

  it('shows non-contradictory TLS SNI hint when dns01 is selected without a bound DNS provider', () => {
    const unboundNode: Schemas['NodeDTO'] = {
      ...MOCK_NODES[0]!,
      public_domain: '',
      dns_provider_id: null,
    };

    renderWithProviders(<Harness node={unboundNode} withZones={false} />);

    expect(screen.getByText(/Target hostname for ACME certificate issuance/i)).toBeInTheDocument();
    expect(screen.queryByText(/Must belong to the bound DNS provider zone/i)).not.toBeInTheDocument();
  });

  it('shows UDP-specific TLS-ALPN-01 notice and supports custom testIdPrefix', async () => {
    const user = userEvent.setup({ delay: null });
    const singboxNode: Schemas['NodeDTO'] = {
      ...MOCK_NODES[0]!,
      core_type: 'singbox',
      public_domain: 'hy2.example.com',
      dns_provider_id: null,
    };

    function UdpHarness() {
      const [draft, setDraft] = useState<XrayClientInboundDraft>({
        ...BASE_DRAFT,
        tls_acme_challenge: 'dns01',
      });
      return (
        <XrayTlsCertSourceFields
          idPrefix="sb-udp"
          isPrimary
          draft={draft}
          errors={{}}
          node={singboxNode}
          coreConfig={{}}
          testIdPrefix="singbox-inbound-tls-acme"
          isUdpProtocol
          onChange={setDraft}
        />
      );
    }

    renderWithProviders(<UdpHarness />);
    expect(screen.getByTestId('singbox-inbound-tls-acme-challenge')).toBeInTheDocument();

    await user.click(screen.getByRole('combobox', { name: /ACME Challenge/i }));
    await user.click(await screen.findByRole('option', { name: /TLS-ALPN-01/i }));
    expect(screen.getByText(/This inbound runs over UDP/i)).toBeInTheDocument();
    expect(screen.getByText(/TCP port 443/i)).toBeInTheDocument();
  });
});
