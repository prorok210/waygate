import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { AuthProvider } from '@/modules/auth';
import { renderWithProviders } from '@/test/testUtils';
import { subscriptionsApi } from '../api/subscriptions.queries';
import { SubscriptionDeliveryDrawer } from '../ui/SubscriptionDeliveryDrawer';

function makeSub(overrides: Partial<Schemas['SubscriptionDTO']> = {}): Schemas['SubscriptionDTO'] {
  return {
    id: 10,
    user_id: 1,
    username: 'alice.ops',
    user_display_name: 'Alice Vance',
    user_status: 'active',
    name: 'laptop-main',
    status: 'active',
    sub_token: 'tok_example_01',
    sub_url: 'https://sub.example.com/sub/tok_example_01',
    vless_uuid: '550e8400-e29b-41d4-a716-446655440000',
    xray_email: 'alice.ops/laptop-main',
    traffic_limit_bytes: 100 * 1024 ** 3,
    traffic_used_bytes: 42.8 * 1024 ** 3,
    traffic_reset_strategy: 'month',
    last_reset_at: '2026-11-01T00:00:00Z',
    expire_at: '2027-01-15T00:00:00Z',
    connected_ip: '192.0.2.84',
    chain_ids: [1],
    chains: [
      {
        chain_id: 1,
        chain_name: 'eu-xhttp-relay',
        chain_label: 'EU Relay',
        client_uuid: '11111111-2222-4333-8444-555555555555',
      },
    ],
    note: '',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-11-10T00:00:00Z',
    ...overrides,
  };
}

function makePreview(
  overrides: Partial<Schemas['SubscriptionPreviewDTO']> = {},
): Schemas['SubscriptionPreviewDTO'] {
  return {
    sub_url: 'https://sub.example.com/sub/tok_example_01',
    qr_svg:
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" width="240" height="240"><rect width="10" height="10" fill="#ffffff"/><path fill="#000000" d="M1 1h3v3H1z"/><script>alert(1)</script></svg>',
    formats: {
      vless: 'vless://550e8400-e29b-41d4-a716-446655440000@192.0.2.10:443?type=xhttp#eu-xhttp-relay',
      singbox: 'https://sub.example.com/sub/tok_example_01?format=singbox',
      clash: 'https://sub.example.com/sub/tok_example_01?format=clash',
      html: 'https://sub.example.com/sub/tok_example_01?format=html',
      json: 'https://sub.example.com/sub/tok_example_01?format=json',
    },
    ...overrides,
  };
}

const sampleChains: Schemas['ChainDTO'][] = [
  {
    id: 1,
    name: 'eu-xhttp-relay',
    label: 'EU Relay',
    enabled: true,
    entry_port: 443,
    egress_mode: 'direct',
    gateway_id: null,
    hops: [
      {
        id: 1,
        hop_order: 0,
        kind: 'node',
        node_id: 7,
        node_name: 'edge-eu-01',
        gateway_id: null,
        gateway_name: '',
        transit_family: 'ipv4',
        transit_inbound_tag: '',
        fallback_transit_inbound_tag: '',
        transit_uuid: '',
      },
    ],
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  },
];

const sampleNodes: Schemas['NodeDTO'][] = [
  {
    id: 7,
    name: 'edge-eu-01',
    enabled: true,
    agent_addr: '10.250.0.11:9223',
    behind_sni_mux: false,
    client_transport: 'xhttp',
    cover_tls_port: 9443,
    direct_port: 8443,
    dns_provider_id: null,
    dns_provider_meta: {},
    exit_sni_mux: false,
    host_label_base: 'Edge',
    ipv4_drift: false,
    ipv6_drift: false,
    last_config_hash: 'abc123',
    last_error: '',
    last_seen_at: '2026-11-10T00:00:00Z',
    last_xray_version: '25.1.1',
    public_domain: 'eu01.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '',
    publish_ipv6: false,
    reality_dest: 'cdn.example.com:443',
    reality_mode: 'external',
    reality_public_key: 'example-pub',
    reality_short_id: 'a1b2c3d4',
    reality_sni: 'cdn.example.com',
    transit_port: 8444,
    transit_transport: 'xhttp',
    wg_ip: '10.250.0.11',
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  },
];

function renderDrawer(sub: Schemas['SubscriptionDTO']) {
  return renderWithProviders(
    <SubscriptionDeliveryDrawer
      open
      onOpenChange={vi.fn()}
      subscriptionId={sub.id}
      initialSubscription={sub}
      chains={sampleChains}
      nodes={sampleNodes}
    />,
  );
}

describe('SubscriptionDeliveryDrawer', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders white-backed QR safely without scripts, copies URL, and derives xray links', async () => {
    const user = userEvent.setup({ delay: null });
    const sub = makeSub();
    const preview = makePreview();
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(preview);

    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    });

    renderDrawer(sub);

    const qrImg = await screen.findByRole('img', {
      name: 'Subscription QR code for alice.ops / laptop-main',
    });
    const src = qrImg.getAttribute('src') ?? '';
    expect(src.startsWith('data:image/svg+xml;charset=utf-8,')).toBe(true);
    const decodedSvg = decodeURIComponent(src.replace('data:image/svg+xml;charset=utf-8,', ''));
    expect(decodedSvg).not.toContain('<script');
    expect(decodedSvg).toContain('<path');

    const qrFrame = qrImg.parentElement;
    expect(qrFrame?.className).toContain('bg-white');
    expect(qrFrame?.className).toContain('p-2');

    expect(screen.getByText('https://sub.example.com/sub/tok_example_01?format=xray')).toBeInTheDocument();
    expect(
      screen.getByText('https://sub.example.com/sub/tok_example_01?format=xray-json'),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Copy URL' }));
    expect(writeText).toHaveBeenCalledWith('https://sub.example.com/sub/tok_example_01');
  });

  it('switches across all 5 format tabs (including keyboard navigation) and shows Sing-Box XHTTP warning banner', async () => {
    const user = userEvent.setup({ delay: null });
    const sub = makeSub();
    const preview = makePreview();
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(preview);

    renderDrawer(sub);

    await screen.findByText(preview.formats.vless);

    const vlessTab = screen.getByRole('tab', { name: 'VLESS' });
    const singboxTab = screen.getByRole('tab', { name: 'sing-box' });
    vlessTab.focus();
    await user.keyboard('{ArrowRight}');
    expect(singboxTab).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByText(preview.formats.singbox)).toBeInTheDocument();
    expect(
      await screen.findByText(
        'sing-box format does not natively support Xray XHTTP transport; use VLESS, Clash, or Xray JSON.',
      ),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'Clash' }));
    expect(screen.getByText(preview.formats.clash)).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'HTML' }));
    expect(screen.getByText(preview.formats.html)).toBeInTheDocument();

    await user.click(screen.getByRole('tab', { name: 'JSON' }));
    expect(screen.getByText(preview.formats.json)).toBeInTheDocument();
  });

  it('renders clean Unlimited pill instead of empty segmented quota bar when traffic_limit_bytes is 0', async () => {
    const unlimitedSub = makeSub({
      name: 'phone-unlimited',
      traffic_limit_bytes: 0,
      traffic_used_bytes: 12.1 * 1024 ** 3,
    });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(unlimitedSub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(makePreview());

    renderDrawer(unlimitedSub);

    expect(await screen.findByTestId('unlimited-quota-pill')).toHaveTextContent('Unlimited');
    expect(screen.getByText('12.1 GiB used')).toBeInTheDocument();
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();
  });

  it('prompts two-mode ConfirmDialog on Rotate Token defaulting to full revoke/reissue and supporting link-only mode', async () => {
    const user = userEvent.setup({ delay: null });
    const sub = makeSub();
    const rotated = makeSub({
      sub_token: 'tok_example_02',
      sub_url: 'https://sub.example.com/sub/tok_example_02',
      vless_uuid: '00000000-0000-4000-8000-000000009999',
    });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(makePreview());
    const rotateSpy = vi.spyOn(subscriptionsApi, 'rotateToken').mockResolvedValue(rotated);

    renderDrawer(sub);

    await screen.findByText('https://sub.example.com/sub/tok_example_01');
    await user.click(screen.getByRole('button', { name: 'Rotate Token' }));

    const alertDialog = screen.getByRole('alertdialog');
    const fullRadio = within(alertDialog).getByRole('radio', {
      name: /Revoke & reissue credentials \+ subscription link/i,
    });
    const linkOnlyRadio = within(alertDialog).getByRole('radio', {
      name: /Rotate subscription link only/i,
    });
    expect(fullRadio).toBeChecked();
    expect(linkOnlyRadio).not.toBeChecked();
    expect(within(alertDialog).getByRole('button', { name: 'Revoke & Reissue' })).toBeInTheDocument();

    await user.click(within(alertDialog).getByRole('button', { name: 'Revoke & Reissue' }));
    await waitFor(() => {
      expect(rotateSpy).toHaveBeenCalledWith(10, { rotate_credentials: true });
    });

    // Re-open dialog: defaults back to full mode, then selecting link-only updates the confirm label and sends rotate_credentials: false.
    await user.click(screen.getByRole('button', { name: 'Rotate Token' }));
    const alertDialog2 = screen.getByRole('alertdialog');
    expect(
      within(alertDialog2).getByRole('radio', {
        name: /Revoke & reissue credentials \+ subscription link/i,
      }),
    ).toBeChecked();
    expect(within(alertDialog2).getByRole('button', { name: 'Revoke & Reissue' })).toBeInTheDocument();
    await user.click(
      within(alertDialog2).getByRole('radio', {
        name: /Rotate subscription link only/i,
      }),
    );
    await user.click(within(alertDialog2).getByRole('button', { name: 'Rotate Link Only' }));
    await waitFor(() => {
      expect(rotateSpy).toHaveBeenLastCalledWith(10, { rotate_credentials: false });
    });
  });

  it('displays inactive warning banner when sub or owner user is inactive while keeping sub_url visible', async () => {
    const user = userEvent.setup({ delay: null });
    const disabledSub = makeSub({ status: 'disabled' });
    const reactivatedSub = makeSub({ status: 'active' });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(disabledSub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(makePreview());
    const patchSpy = vi.spyOn(subscriptionsApi, 'patch').mockResolvedValue(reactivatedSub);

    renderDrawer(disabledSub);

    expect(
      await screen.findByText(
        'Subscription unavailable — Public listener returns 403 for client formats until reactivated',
      ),
    ).toBeInTheDocument();
    expect(screen.getByText('https://sub.example.com/sub/tok_example_01')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Enable' }));
    await waitFor(() => {
      expect(patchSpy).toHaveBeenCalledWith(10, { status: 'active' });
    });
  });

  it('derives &format=xray when sub_url has query params, strips onload= from qr_svg, and shows warning when owner user is disabled', async () => {
    const sub = makeSub({ user_status: 'disabled', status: 'active' });
    const preview = makePreview({
      sub_url: 'https://sub.example.com/sub?token=tok_example_01',
      qr_svg:
        '<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)" viewBox="0 0 4 4"><rect width="4" height="4" onclick="alert(2)"/></svg>',
    });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(preview);

    renderDrawer(sub);

    expect(
      await screen.findByText(
        'Subscription unavailable — Public listener returns 403 for client formats until reactivated',
      ),
    ).toBeInTheDocument();

    expect(
      await screen.findByText('https://sub.example.com/sub?token=tok_example_01&format=xray'),
    ).toBeInTheDocument();
    expect(
      screen.getByText('https://sub.example.com/sub?token=tok_example_01&format=xray-json'),
    ).toBeInTheDocument();

    const qrImg = await screen.findByRole('img', {
      name: 'Subscription QR code for alice.ops / laptop-main',
    });
    const decodedSvg = decodeURIComponent(
      (qrImg.getAttribute('src') ?? '').replace('data:image/svg+xml;charset=utf-8,', ''),
    );
    expect(decodedSvg).not.toContain('onload');
    expect(decodedSvg).not.toContain('onclick');
  });

  it('displays Online IPs chips with overflow badge in the delivery drawer hero and Offline when empty', async () => {
    const multiSub = makeSub({
      connected_ip: '192.0.2.84, 198.51.100.12, 203.0.113.5, 2001:db8::9',
    });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(multiSub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(makePreview());

    const { unmount } = renderDrawer(multiSub);

    expect(await screen.findByText('Online IPs')).toBeInTheDocument();
    expect(screen.getAllByTestId('online-ip-chip').map((el) => el.textContent)).toEqual([
      '192.0.2.84',
      '198.51.100.12',
      '203.0.113.5',
    ]);
    expect(screen.getByTestId('online-ips-overflow')).toHaveTextContent('+1');
    unmount();

    const offlineSub = makeSub({ connected_ip: null });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(offlineSub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(makePreview());

    renderDrawer(offlineSub);
    expect(await screen.findByText('Offline')).toBeInTheDocument();
  });

  it('switches between primary and mirror URLs, updates QR/copy/formats, and persists default mirror selection', async () => {
    window.localStorage.removeItem('waygate.sub_delivery.default_origin');
    const user = userEvent.setup({ delay: null });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    const sub = makeSub();
    const mirrorQrSvg =
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8"/></svg>';
    const preview = makePreview({
      mirrors: [
        {
          base_url: 'https://sub-ru.example.com',
          sub_url: 'https://sub-ru.example.com/sub/tok_example_01',
          qr_svg: mirrorQrSvg,
          formats: {
            vless: 'https://sub-ru.example.com/sub/tok_example_01?format=vless',
            singbox: 'https://sub-ru.example.com/sub/tok_example_01?format=singbox',
            clash: 'https://sub-ru.example.com/sub/tok_example_01?format=clash',
            html: 'https://sub-ru.example.com/sub/tok_example_01?format=html',
            json: 'https://sub-ru.example.com/sub/tok_example_01?format=json',
          },
        },
      ],
    });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(sub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(preview);

    const { unmount } = renderDrawer(sub);

    const mirrorsGroup = await screen.findByRole('group', {
      name: 'Subscription URL sources and mirrors',
    });
    expect(mirrorsGroup).toBeInTheDocument();

    // Initially primary URL is active
    expect(screen.getByText('https://sub.example.com/sub/tok_example_01')).toBeInTheDocument();
    expect(
      screen.getByText(
        'vless://550e8400-e29b-41d4-a716-446655440000@192.0.2.10:443?type=xhttp#eu-xhttp-relay',
      ),
    ).toBeInTheDocument();

    // Switch to mirror
    const mirrorBtn = screen.getByRole('button', { name: /Mirror 1/i });
    await user.click(mirrorBtn);

    expect(screen.getByText('https://sub-ru.example.com/sub/tok_example_01')).toBeInTheDocument();
    expect(
      screen.getByText('https://sub-ru.example.com/sub/tok_example_01?format=vless'),
    ).toBeInTheDocument();
    expect(screen.getByText('https://sub-ru.example.com/sub/tok_example_01?format=xray')).toBeInTheDocument();

    const qrImg = screen.getByRole('img', {
      name: 'Subscription QR code for alice.ops / laptop-main',
    });
    expect(decodeURIComponent(qrImg.getAttribute('src') ?? '')).toContain('viewBox="0 0 8 8"');

    await user.click(screen.getByRole('button', { name: 'Copy URL' }));
    expect(writeText).toHaveBeenCalledWith('https://sub-ru.example.com/sub/tok_example_01');

    // Set mirror as default for copy & QR
    await user.click(screen.getByRole('button', { name: 'Use as default for copy & QR' }));
    expect(screen.getByText('Default for copy & QR')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Default for copy & QR' })).not.toBeInTheDocument();
    expect(window.localStorage.getItem('waygate.sub_delivery.default_origin')).toBe(
      'https://sub-ru.example.com',
    );
    unmount();

    // Reopen drawer: saved default mirror is automatically selected
    renderDrawer(sub);
    expect(await screen.findByText('https://sub-ru.example.com/sub/tok_example_01')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Mirror 1/i })).toHaveAttribute('aria-pressed', 'true');
    window.localStorage.removeItem('waygate.sub_delivery.default_origin');
  });

  it('does not expose relative path/token as host badge in Primary source pill when sub_base_url is unset', async () => {
    window.localStorage.removeItem('waygate.sub_delivery.default_origin');
    const relSub = makeSub({ sub_url: '/sub/tok_secret_rel_01' });
    const relPreview = makePreview({
      sub_url: '/sub/tok_secret_rel_01',
      formats: {
        vless: '/sub/tok_secret_rel_01?format=vless',
        singbox: '/sub/tok_secret_rel_01?format=singbox',
        clash: '/sub/tok_secret_rel_01?format=clash',
        html: '/sub/tok_secret_rel_01?format=html',
        json: '/sub/tok_secret_rel_01?format=json',
      },
      mirrors: [
        {
          base_url: 'https://sub-ru.example.com',
          sub_url: 'https://sub-ru.example.com/sub/tok_secret_rel_01',
          qr_svg:
            '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8"/></svg>',
          formats: {
            vless: 'https://sub-ru.example.com/sub/tok_secret_rel_01?format=vless',
            singbox: 'https://sub-ru.example.com/sub/tok_secret_rel_01?format=singbox',
            clash: 'https://sub-ru.example.com/sub/tok_secret_rel_01?format=clash',
            html: 'https://sub-ru.example.com/sub/tok_secret_rel_01?format=html',
            json: 'https://sub-ru.example.com/sub/tok_secret_rel_01?format=json',
          },
        },
      ],
    });
    vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(relSub);
    vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(relPreview);

    renderDrawer(relSub);

    const primaryBtn = await screen.findByRole('button', { name: /Primary/i });
    expect(primaryBtn).not.toHaveTextContent('tok_secret_rel_01');
  });

  it('shows localized read-only notice for Viewer accounts without calling GET /subscriptions/{id}/subscription', async () => {
    const maskedSub = makeSub({
      sub_token: '',
      sub_url: '',
      mirror_urls: [],
      vless_uuid: '',
      chains: [
        {
          chain_id: 1,
          chain_name: 'eu-xhttp-relay',
          chain_label: 'EU Relay',
          client_uuid: '',
        },
      ],
    });
    const getSpy = vi.spyOn(subscriptionsApi, 'get').mockResolvedValue(maskedSub);
    const linksSpy = vi.spyOn(subscriptionsApi, 'links').mockResolvedValue(makePreview());

    renderWithProviders(
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 5, username: 'audit-viewer', role: 'viewer', totp_enabled: false }}
      >
        <SubscriptionDeliveryDrawer
          open
          onOpenChange={vi.fn()}
          subscriptionId={maskedSub.id}
          initialSubscription={maskedSub}
          chains={sampleChains}
          nodes={sampleNodes}
          onEditSubscription={vi.fn()}
        />
      </AuthProvider>,
    );

    const restrictedBanner = await screen.findByTestId('delivery-viewer-restricted');
    expect(restrictedBanner).toHaveTextContent('Subscription credentials restricted');
    expect(screen.getByText('eu-xhttp-relay')).toBeInTheDocument();
    expect(screen.queryByText(/client_uuid:/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Edit Subscription' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Rotate Token' })).not.toBeInTheDocument();
    expect(linksSpy).not.toHaveBeenCalled();
    expect(getSpy).toHaveBeenCalled();
  });
});
