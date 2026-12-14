import { expect, fn, userEvent, within } from 'storybook/test';
import preview from '../../../../../.storybook/preview';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { buildMockNodeSubscriptionPreviews } from '@/app/mocks/fixturesSubPreview';
import { NodeConfigPreviewView } from './NodeConfigPreviewView';

const sampleConfigJson = JSON.stringify(
  {
    inbounds: [
      {
        tag: 'vless-in-client',
        listen: '0.0.0.0',
        port: 8443,
        protocol: 'vless',
        streamSettings: {
          network: 'xhttp',
          security: 'tls',
          xhttpSettings: { path: '/wg-xhttp', mode: 'auto', host: 'cdn.example.com' },
          tlsSettings: {
            serverName: 'origin.example.com',
            alpn: ['h2', 'http/1.1'],
            rejectUnknownSni: true,
            certificates: [
              {
                certificateFile: '/etc/ssl/certs/waygate.pem',
                keyFile: '/etc/ssl/private/waygate.key',
              },
            ],
          },
        },
      },
    ],
  },
  null,
  2,
);

const sampleSubPreviews = buildMockNodeSubscriptionPreviews(
  MOCK_NODES[0]!,
  'xray',
  'managed',
  {
    client_transport: 'xhttp',
    security_mode: 'tls',
    tls_cert_file: '/etc/ssl/certs/waygate.pem',
    tls_key_file: '/etc/ssl/private/waygate.key',
    tls_sni: 'origin.example.com',
    tls_alpn: ['h2', 'http/1.1'],
    cdn_host: 'edge-cdn.example.com',
    cdn_port: 443,
    xhttp_host: 'cdn.example.com',
    xhttp_download: {
      enabled: true,
      target_mode: 'explicit',
      address: 'dl-cdn.example.com',
      port: 443,
      security: 'tls',
      sni: 'dl-cdn.example.com',
      alpn: ['h2'],
    },
  },
  MOCK_NODES,
);

const meta = preview.meta({
  title: 'Nodes/NodeConfigPreviewView',
  component: NodeConfigPreviewView,
  args: {
    configFormat: 'json',
    renderedFilename: 'config.json',
    candidateText: sampleConfigJson,
    candidateHash: 'e4b2c109deadbeef',
    secretsMasked: false,
    revealSecrets: false,
    previewPending: false,
    subscriptionPreviews: sampleSubPreviews,
    onToggleRevealSecrets: fn(),
    onCopy: fn(),
    onClose: fn(),
  },
});

export const ConfigAndSubscriptionTabs = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole('tab', { name: 'VLESS' }));
    await expect(canvas.getByTestId('node-config-preview-code')).toHaveTextContent('security=tls');
    await userEvent.click(canvas.getByRole('tab', { name: 'Clash' }));
    await expect(canvas.getByTestId('node-config-preview-code')).toHaveTextContent('download-settings');
  },
});

export const EmptyEndpointsWarning = meta.story({
  args: {
    subscriptionPreviews: {
      vless: '',
      clash: '',
      singbox: '',
      xray: '',
      endpoints_count: 0,
      synthetic: true,
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole('tab', { name: 'VLESS' }));
    await expect(canvas.getByText(/No subscription endpoints emitted/i)).toBeInTheDocument();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});

export const LoadingState = meta.story({
  args: {
    candidateText: '',
    candidateHash: '',
    previewPending: true,
    subscriptionPreviews: null,
  },
});

export const LongLinesOverflow = meta.story({
  args: {
    subscriptionPreviews: {
      vless:
        'vless://00000000-0000-4000-8000-000000000001@very-long-edge-cdn-hostname-eu-central-01.example.com:443?encryption=none&security=tls&sni=origin-eu-central-01.example.com&fp=firefox&alpn=h2%2Chttp%2F1.1&type=xhttp&host=cdn-edge.example.com&path=%2Fwg-xhttp-very-long-custom-path&mode=packet-up&extra=%7B%22xPaddingBytes%22%3A%22100-1000%22%2C%22downloadSettings%22%3A%7B%22address%22%3A%22dl-cdn-eu-central-01.example.com%22%2C%22port%22%3A443%2C%22network%22%3A%22xhttp%22%2C%22security%22%3A%22tls%22%7D%7D#Waygate-EU-CDN-Split',
      clash: sampleSubPreviews?.clash ?? '',
      singbox: sampleSubPreviews?.singbox ?? '',
      xray: sampleSubPreviews?.xray ?? '',
      endpoints_count: 1,
      synthetic: false,
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole('tab', { name: 'VLESS' }));
    await expect(canvas.getByTestId('node-config-preview-code')).toHaveTextContent('dl-cdn-eu-central-01');
  },
});
