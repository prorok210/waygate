import { describe, expect, it } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { type TranslateFn, translate } from '@/i18n';
import {
  createEmptyTransitInboundDraft,
  draftFromTransitInboundConfig,
  transitInboundConfigFromDraft,
} from '../model/transitInboundsModel';
import { validateTransitInboundDraft } from '../model/transitInboundsValidation';
import { TransitInboundsSection } from '../ui/NodeConfigWorkbench/TransitInboundsSection';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

const t: TranslateFn = (key, vars) => translate('en', key, vars);

describe('sing-box anytls transit inbound model, validation & UI', () => {
  it('serializes and round-trips anytls fields while omitting VLESS-only fields and locking TLS', () => {
    const draft = {
      ...createEmptyTransitInboundDraft(8445),
      tag: 'anytls-tr',
      protocol: 'anytls' as const,
      security_mode: 'reality' as const,
      transport: 'grpc' as const,
      grpc_service_name: 'should-be-omitted',
      ws_path: '/omit',
      reality_sni: 'omit.example.com',
      tls_cert_file: '/etc/sing-box/cert.pem',
      tls_key_file: '/etc/sing-box/key.pem',
      tls_sni: 'anytls.example.com',
      tls_alpn: ['h2'],
      padding_scheme_text: 'stop=8\n0=30-30\n',
      idle_session_check_interval: '20s',
      idle_session_timeout: '45s',
      min_idle_session: '3',
    };

    const cfg = transitInboundConfigFromDraft(draft, 'singbox') as Record<string, unknown>;
    expect(cfg.protocol).toBe('anytls');
    expect(cfg.security_mode).toBe('tls');
    expect(cfg.padding_scheme).toEqual(['stop=8', '0=30-30']);
    expect(cfg.idle_session_check_interval).toBe('20s');
    expect(cfg.idle_session_timeout).toBe('45s');
    expect(cfg.min_idle_session).toBe(3);
    expect(cfg.transport).toBeUndefined();
    expect(cfg.ws_path).toBeUndefined();
    expect(cfg.grpc_service_name).toBeUndefined();
    expect(cfg.reality_sni).toBeUndefined();

    const parsed = draftFromTransitInboundConfig(
      cfg as unknown as Parameters<typeof draftFromTransitInboundConfig>[0],
      'singbox',
    );
    expect(parsed.protocol).toBe('anytls');
    expect(parsed.security_mode).toBe('tls');
    expect(parsed.padding_scheme_text).toBe('stop=8\n0=30-30');
    expect(parsed.idle_session_check_interval).toBe('20s');
    expect(parsed.idle_session_timeout).toBe('45s');
    expect(parsed.min_idle_session).toBe('3');
  });

  it('validates anytls padding_scheme, idle_session durations, and min_idle_session bounds', () => {
    const base = {
      ...createEmptyTransitInboundDraft(8446),
      tag: 'anytls-val',
      protocol: 'anytls' as const,
      security_mode: 'tls' as const,
      tls_cert_file: '/etc/sing-box/cert.pem',
      tls_key_file: '/etc/sing-box/key.pem',
      tls_sni: 'anytls.example.com',
    };

    const ok = validateTransitInboundDraft({
      draft: {
        ...base,
        padding_scheme_text: 'stop=8\n0=30-30',
        idle_session_check_interval: '30s',
        idle_session_timeout: '1m30s',
        min_idle_session: '2',
      },
      coreConfig: { transit_port: 8444 },
      coreKind: 'singbox',
      t,
    });
    expect(ok).toEqual({});

    const bad = validateTransitInboundDraft({
      draft: {
        ...base,
        padding_scheme_text: 'bad\x07line',
        idle_session_check_interval: '0s',
        idle_session_timeout: 'not-a-duration',
        min_idle_session: '1025',
      },
      coreConfig: { transit_port: 8444 },
      coreKind: 'singbox',
      t,
    });
    expect(bad.padding_scheme).toBeTruthy();
    expect(bad.idle_session_check_interval).toBeTruthy();
    expect(bad.idle_session_timeout).toBeTruthy();
    expect(bad.min_idle_session).toBeTruthy();
  });

  it('renders anytls badge and locks drawer to TLS when switching protocol to anytls on sing-box', async () => {
    const user = userEvent.setup({ delay: null });
    const node = makeNode({
      id: 88,
      name: 'sb-anytls-node',
      core_type: 'singbox',
      public_domain: 'sb.example.com',
    });
    const { wrapper } = renderWithProviders(
      <TransitInboundsSection
        coreKind="singbox"
        node={node}
        chains={[]}
        coreConfig={{
          transit_port: 8444,
          transit_inbounds: [
            {
              tag: 'at-8445',
              enabled: true,
              protocol: 'anytls',
              port: 8445,
              security_mode: 'tls',
              tls_cert_file: '/etc/sing-box/cert.pem',
              tls_key_file: '/etc/sing-box/key.pem',
              tls_sni: 'sb.example.com',
            },
          ],
        }}
        onChangeConfig={() => {}}
      />,
    );
    render(wrapper);

    expect(screen.getByTestId('singbox-transit-inbound-row-at-8445')).toHaveTextContent(/anytls/i);

    await user.click(screen.getByTestId('singbox-add-transit-inbound-btn'));
    const form = await screen.findByTestId('transit-inbound-drawer-form');
    const protocolSelect = within(form).getByRole('combobox', { name: /^Protocol$/i });
    await user.click(protocolSelect);
    await user.click(await screen.findByRole('option', { name: /AnyTLS/i }));

    expect(within(form).getByTestId('transit-inbound-padding-scheme-input')).toBeVisible();
    const secCombo = within(form).getByLabelText('Security Mode');
    expect(secCombo).toBeDisabled();
    expect(secCombo).toHaveTextContent(/TLS/i);
    expect(within(form).queryByLabelText('Transport')).toBeNull();
  });
});
