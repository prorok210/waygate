import { HttpResponse, delay, http } from 'msw';
import { expect, fn, screen, within } from 'storybook/test';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import preview from '../../../../.storybook/preview';
import { GatewayFormDrawer } from './GatewayFormDrawer';

const SAMPLE_VLESS_URI =
  'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=tls&sni=up.example.com&fp=firefox#eu-xhttp-01';

const meta = preview.meta({
  title: 'Gateways/GatewayFormDrawer',
  component: GatewayFormDrawer,
  parameters: { useMsw: true },
  args: {
    open: true,
    onOpenChange: fn(),
    editingGateway: null,
    enabledNodes: MOCK_NODES.filter((n) => n.enabled),
    nodesReady: true,
    probeNodeLabel: 'core-de-02',
  },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const CreateDefaultUriMode = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByRole('radio', { name: 'From URI' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await expect(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i)).toBeVisible();
  },
});

export const CreateProbeSucceeded = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('Probe Succeeded');
    await expect(result).toHaveTextContent('24 ms');
    await expect(result).toHaveTextContent('198.51.100.40');
  },
});

let releaseProbingLoading: (() => void) | null = null;

export const CreateProbingLoading = meta.story({
  beforeEach({ msw }) {
    let gateResolve: (() => void) | null = null;
    const gate = new Promise<void>((resolve) => {
      gateResolve = resolve;
    });
    releaseProbingLoading = () => gateResolve?.();

    msw.use(
      http.post('/api/v1/gateways/probe', async () => {
        await Promise.race([gate, delay(4000)]);
        return HttpResponse.json({
          ok: true,
          rtt_ms: 21,
          egress_ip: '198.51.100.40',
          probed_at: '2026-12-02T15:00:00Z',
        });
      }),
    );

    return () => {
      gateResolve?.();
      releaseProbingLoading = null;
    };
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    try {
      await expect(await within(dialog).findByRole('button', { name: /Probing/i })).toBeDisabled();
    } finally {
      releaseProbingLoading?.();
    }
    await expect(await screen.findByTestId('gateway-probe-result')).toHaveTextContent('21 ms');
  },
});

export const CreateProbeFailed = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(
      within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i),
      'socks5://fail.example.com:1080#failing-gw',
    );
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const errBox = await screen.findByTestId('gateway-probe-error');
    await expect(errBox).toHaveTextContent('Probe Failed');
    await expect(errBox).toHaveTextContent(/tls handshake timeout/i);
  },
});

export const CreateProbeValidationError = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(
      within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i),
      'socks5://127.0.0.1:1080#loopback',
    );
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const errBox = await screen.findByTestId('gateway-probe-error');
    await expect(errBox).toHaveTextContent(/forbidden/i);
  },
});

export const CreateSaveApiError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.post('/api/v1/gateways', () =>
        HttpResponse.json({ error: 'gateway name already exists', code: 'conflict' }, { status: 409 }),
      ),
    );
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Display Name/i), 'dup-gateway');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Create Gateway' }));
    await expect(await within(dialog).findByText(/gateway name already exists/i)).toBeVisible();
  },
});

export const CreateManualConfigMode = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Raw Proxy URI or WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('radio', { name: 'Manual Config' }));
    await expect(within(dialog).getByRole('radio', { name: 'Manual Config' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await expect(within(dialog).getByLabelText(/Host \/ IP/i)).toHaveValue('198.51.100.40');
  },
});

export const EditGatewayWithProbe = meta.story({
  args: {
    editingGateway: MOCK_GATEWAYS[0]!,
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByText('203.0.113.55:443')).toBeVisible();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('Probe Succeeded');
  },
});

export const EditIPv6Gateway = meta.story({
  args: {
    editingGateway: {
      ...MOCK_GATEWAYS[0]!,
      id: 99,
      name: 'gw-v6-edge-01',
      summary: {
        ...MOCK_GATEWAYS[0]!.summary,
        host: '2001:db8::55',
        port: 443,
      },
    },
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByText('[2001:db8::55]:443')).toBeVisible();
  },
});

export const MobileViewport = meta.story({
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
});

export const LongNameAndUriOverflow = meta.story({
  args: {
    editingGateway: {
      ...MOCK_GATEWAYS[0]!,
      name: 'very-long-external-upstream-gateway-identifier-eu-central-frankfurt-primary-01',
      summary: {
        ...MOCK_GATEWAYS[0]!.summary,
        sni: 'very-long-upstream-origin-subdomain.eu-central.example.com',
      },
    },
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(
      within(dialog).getByLabelText(/Replacement Raw Proxy URI or WireGuard INI/i),
      'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=reality&sni=very-long-upstream-origin-subdomain.eu-central.example.com&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=0123456789abcdef&path=%2Fvery%2Flong%2Fxhttp%2Fendpoint#very-long-external-upstream-gateway-identifier',
    );
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.type(within(dialog).getByLabelText(/Прокси URI или WireGuard INI/i), SAMPLE_VLESS_URI);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Проверить' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('24 мс');
  },
});
