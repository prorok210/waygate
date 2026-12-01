import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import { chainsApi } from '@/modules/chains';
import { coresApi } from '@/modules/cores';
import { nodesApi } from '@/modules/nodes';
import {
  SAMPLE_CORES,
  makeChain,
  makeNode,
  renderWithProviders,
} from '@/modules/nodes/__tests__/testHelpers';
import { settingsApi } from '@/modules/settings';
import { CoresPage } from '@/pages/CoresPage';

describe('CoresPage (S04b /cores)', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(coresApi, 'list').mockResolvedValue({ items: SAMPLE_CORES });
    vi.spyOn(nodesApi, 'list').mockResolvedValue({
      items: [
        makeNode({
          id: 1,
          name: 'exit-us-03',
          core_type: 'xray',
          config_mode: 'managed',
          public_ipv4: '203.0.113.77',
          last_error: 'agent health check timed out',
        }),
        makeNode({
          id: 2,
          name: 'core-de-02',
          core_type: 'xray',
          config_mode: 'template',
          public_ipv4: '198.51.100.42',
          last_error: '',
        }),
        makeNode({
          id: 3,
          name: 'edge-eu-01',
          core_type: 'haproxy',
          config_mode: 'managed',
          public_ipv4: '192.0.2.10',
          core_config: { default_listen_port: 443 },
          last_error: '',
        }),
      ],
    });
    vi.spyOn(settingsApi, 'getCore').mockResolvedValue({
      default_fingerprint: 'firefox',
      xhttp_path: '/xhttp',
      xhttp_mode: 'stream-one',
      x_padding_bytes: '100-1000',
      clash_template: 'proxies:\n  - name: custom\n',
      singbox_template: '',
      xray_json_template: '',
    });
    vi.spyOn(chainsApi, 'list').mockResolvedValue({
      items: [
        makeChain({
          id: 30,
          name: 'eu-xhttp',
          hops: [
            {
              id: 1,
              hop_order: 0,
              kind: 'node',
              node_id: 3,
              node_name: 'edge-eu-01',
              gateway_id: null,
              gateway_name: '',
              transit_family: 'wg0',
              transit_uuid: '',
            },
            {
              id: 2,
              hop_order: 1,
              kind: 'node',
              node_id: 2,
              node_name: 'core-de-02',
              gateway_id: null,
              gateway_name: '',
              transit_family: 'wg0',
              transit_uuid: '',
            },
          ],
        }),
      ],
    });
  });

  it('renders InfraSubContext active=cores, Secondary Template Settings (no Primary CTA), driver cards, matrix links, and template defaults', async () => {
    const { wrapper } = renderWithProviders(<CoresPage />, { initialEntries: ['/cores'] });
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'Cores & Templates' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Cores' })).toHaveAttribute('aria-current', 'page');

    // Template Settings is Secondary; catalog header has NO Primary CTA button
    const settingsBtn = screen.getByRole('button', { name: 'Template Settings' });
    expect(settingsBtn).toHaveAttribute('data-variant', 'secondary');
    const primaryButtons = screen
      .getAllByRole('button')
      .filter((btn) => btn.getAttribute('data-variant') === 'primary');
    expect(primaryButtons).toHaveLength(0);

    // CoreDriverCards for xray & haproxy
    const xrayCard = await screen.findByTestId('core-driver-card-xray');
    expect(within(xrayCard).getByText('2 bound · 1 up')).toBeInTheDocument();
    expect(within(xrayCard).getByText('Client Termination')).toBeInTheDocument();
    expect(within(xrayCard).getByText(/1 node\(s\) need attention \(exit-us-03\)/i)).toBeInTheDocument();

    const haproxyCard = screen.getByTestId('core-driver-card-haproxy');
    expect(within(haproxyCard).getByText('1 bound · 1 up')).toBeInTheDocument();
    expect(within(haproxyCard).getByText('L4 Passthrough')).toBeInTheDocument();
    expect(within(haproxyCard).getByText(/1 active SNI routes/i)).toBeInTheDocument();

    // NodeCoreMatrix links every node to /nodes/:id?tab=config
    const configureLinks = screen.getAllByRole('link', { name: 'Configure' });
    expect(configureLinks.some((link) => link.getAttribute('href') === '/nodes/1?tab=config')).toBe(true);
    expect(configureLinks.some((link) => link.getAttribute('href') === '/nodes/2?tab=config')).toBe(true);
    expect(configureLinks.some((link) => link.getAttribute('href') === '/nodes/3?tab=config')).toBe(true);

    // CoreTemplatesSummary displays CoreSettingsDTO defaults & template statuses
    expect(screen.getByText('firefox')).toBeInTheDocument();
    expect(screen.getByText('/xhttp')).toBeInTheDocument();
    expect(screen.getByText('stream-one')).toBeInTheDocument();
    expect(screen.getByText('100-1000')).toBeInTheDocument();

    const clashCard = screen.getByTestId('core-template-card-clash');
    expect(within(clashCard).getByText(/Custom ·/i)).toBeInTheDocument();
    const singboxCard = screen.getByTestId('core-template-card-singbox');
    expect(within(singboxCard).getByText('Default')).toBeInTheDocument();
    const xrayTplCard = screen.getByTestId('core-template-card-xray');
    expect(within(xrayTplCard).getByText('Default')).toBeInTheDocument();

    expect(screen.getByRole('link', { name: 'Edit in Settings' })).toHaveAttribute(
      'href',
      '/settings?tab=core',
    );
  });

  it('renders localized Russian copy when lang="ru"', async () => {
    const { wrapper } = renderWithProviders(<CoresPage />, { initialEntries: ['/cores'], lang: 'ru' });
    render(wrapper);

    expect(await screen.findByRole('heading', { name: 'Ядра и шаблоны' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Настройки шаблонов' })).toBeInTheDocument();
  });
});
