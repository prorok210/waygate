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
  args: {
    initialRawConfig: SAMPLE_VLESS_URI,
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const result = await screen.findByTestId('gateway-probe-result');
    await expect(result).toHaveTextContent('Probe Succeeded');
    await expect(result).toHaveTextContent('24 ms');
    await expect(result).toHaveTextContent('198.51.100.40');
  },
});

export const CreateProbeFailed = meta.story({
  args: {
    initialRawConfig: 'socks5://fail.example.com:1080#failing-gw',
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const errBox = await screen.findByTestId('gateway-probe-error');
    await expect(errBox).toHaveTextContent('Probe Failed');
    await expect(errBox).toHaveTextContent(/tls handshake timeout/i);
  },
});

export const CreateProbeValidationError = meta.story({
  args: {
    initialRawConfig: 'socks5://127.0.0.1:1080#loopback',
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Probe' }));
    const errBox = await screen.findByTestId('gateway-probe-error');
    await expect(errBox).toHaveTextContent(/forbidden/i);
  },
});

export const CreateManualConfigMode = meta.story({
  args: {
    initialMode: 'manual',
    initialRawConfig: SAMPLE_VLESS_URI,
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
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
    initialRawConfig:
      'vless://11111111-2222-4333-8444-555555555555@198.51.100.40:443?type=xhttp&security=reality&sni=very-long-upstream-origin-subdomain.eu-central.example.com&fp=chrome&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=0123456789abcdef&path=%2Fvery%2Flong%2Fxhttp%2Fendpoint#very-long-external-upstream-gateway-identifier',
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    initialRawConfig: SAMPLE_VLESS_URI,
    initialProbeResult: {
      ok: true,
      rtt_ms: 28,
      egress_ip: '203.0.113.55',
      probed_at: '2026-12-02T15:00:00Z',
    },
  },
});
