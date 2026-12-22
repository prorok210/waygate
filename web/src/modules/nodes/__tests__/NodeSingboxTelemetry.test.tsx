import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { buildMockTimeseries } from '@/app/mocks/fixturesOps';
import { NodeCoreSetupView, NodeSingboxSpecView } from '@/modules/node-config';
import { NodeOverviewTab, NodeTelemetryTab } from '@/modules/nodes';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

describe('sing-box telemetry & capability UI (#264 / #307)', () => {
  it('displays User Stats capability pill when with_v2ray_api is enabled', () => {
    const node = makeNode({
      id: 12,
      name: 'sb-setup-12',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      installed_cores: [
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: false,
          managed: true,
          build_tags: { known: true, has_v2ray_api: true, has_clash_api: true },
        },
      ],
    });

    const { wrapper } = renderWithProviders(
      <NodeCoreSetupView node={node} activatingCore={null} installActive={false} onActivateCore={vi.fn()} />,
    );
    render(wrapper);

    const card = screen.getByTestId('core-setup-card-singbox');
    expect(card).toHaveTextContent('User Stats');
  });

  it('displays clash_api user stats mode and Active Users chart on official SagerNet build without with_v2ray_api', () => {
    const baseDetail = buildMockNodeDetail(1)!;
    const sbNode = makeNode({
      ...baseDetail.node,
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      traffic_stats_mode: 'clash_api',
      last_core_version: '1.12.0',
      last_xray_version: '',
      installed_cores: [
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: true,
          managed: true,
          build_tags: { known: true, has_v2ray_api: false, has_clash_api: true },
        },
      ],
    });
    const detail = {
      ...baseDetail,
      node: sbNode,
      xray_status: { ...baseDetail.xray_status, xray_up: true, last_xray_version: '' },
    };

    const setup = renderWithProviders(
      <NodeCoreSetupView
        node={sbNode}
        activatingCore={null}
        installActive={false}
        onActivateCore={vi.fn()}
      />,
    );
    const setupRender = render(setup.wrapper);
    expect(screen.getByTestId('core-setup-card-singbox')).toHaveTextContent('User Stats (clash_api)');
    setupRender.unmount();

    const tel = renderWithProviders(
      <NodeTelemetryTab
        detail={detail}
        points={buildMockTimeseries(1, '24h').points}
        range="24h"
        onRangeChange={vi.fn()}
        loading={false}
      />,
    );
    const telRender = render(tel.wrapper);
    expect(screen.getByText('Active Users')).toBeInTheDocument();
    expect(screen.getByTestId('singbox-telemetry-notice')).toHaveTextContent('with_v2ray_api');
    expect(screen.getByTestId('singbox-telemetry-notice')).toHaveTextContent('clash_api');
    telRender.unmount();

    const ov = renderWithProviders(<NodeOverviewTab detail={detail} />);
    const ovRender = render(ov.wrapper);
    expect(screen.getByText('Active Users')).toBeInTheDocument();
    ovRender.unmount();

    const spec = renderWithProviders(<NodeSingboxSpecView node={sbNode} />);
    render(spec.wrapper);
    expect(screen.getByTestId('singbox-stats-mode-badge')).toHaveTextContent('clash_api');
    expect(screen.getByTestId('node-singbox-spec-view')).not.toHaveTextContent('127.0.0.1:10085');
    expect(screen.getByTestId('node-singbox-spec-view')).toHaveTextContent('127.0.0.1:9090');
    expect(screen.getByTestId('singbox-spec-telemetry-note')).toHaveTextContent('with_v2ray_api');
  });

  it('handles minimal build without either API tag and unknown tags safely', () => {
    const baseDetail = buildMockNodeDetail(1)!;
    const minimalNode = makeNode({
      ...baseDetail.node,
      id: 14,
      name: 'sb-minimal',
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      traffic_stats_mode: 'unavailable',
      installed_cores: [
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: true,
          managed: false,
          build_tags: { known: true, has_v2ray_api: false, has_clash_api: false },
        },
      ],
    });
    const minTel = renderWithProviders(
      <NodeTelemetryTab
        detail={{ ...baseDetail, node: minimalNode }}
        points={buildMockTimeseries(1, '24h').points}
        range="24h"
        onRangeChange={vi.fn()}
        loading={false}
      />,
    );
    const minTelRender = render(minTel.wrapper);
    expect(screen.queryByText('Active Users')).not.toBeInTheDocument();
    minTelRender.unmount();

    const minSpec = renderWithProviders(<NodeSingboxSpecView node={minimalNode} />);
    const minRender = render(minSpec.wrapper);
    expect(screen.getByTestId('singbox-stats-mode-badge')).toHaveTextContent('Unavailable');
    expect(screen.getByTestId('singbox-spec-telemetry-note')).toHaveTextContent('with_clash_api');
    minRender.unmount();

    const unknownNode = makeNode({
      id: 15,
      name: 'sb-unknown',
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      installed_cores: [
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: true,
          managed: true,
        },
      ],
    });
    const unkSpec = renderWithProviders(<NodeSingboxSpecView node={unknownNode} />);
    render(unkSpec.wrapper);
    expect(screen.getByTestId('singbox-stats-mode-badge')).toHaveTextContent('clash_api');
    expect(screen.getByTestId('node-singbox-spec-view')).not.toHaveTextContent('127.0.0.1:10085');
    expect(screen.getByTestId('node-singbox-spec-view')).toHaveTextContent('127.0.0.1:9090');
    expect(screen.getByTestId('singbox-spec-telemetry-note')).toHaveTextContent('SagerNet');
  });

  it('hides endpoints and shows config-disabled note when clash_api tag exists but stats are unavailable', () => {
    const baseDetail = buildMockNodeDetail(1)!;
    const disabledCfgNode = makeNode({
      ...baseDetail.node,
      id: 16,
      name: 'sb-clash-disabled-cfg',
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      traffic_stats_mode: 'unavailable',
      installed_cores: [
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: true,
          managed: true,
          build_tags: { known: true, has_v2ray_api: false, has_clash_api: true },
        },
      ],
    });

    const spec = renderWithProviders(<NodeSingboxSpecView node={disabledCfgNode} />);
    const specRender = render(spec.wrapper);
    expect(screen.getByTestId('singbox-stats-mode-badge')).toHaveTextContent('Unavailable');
    expect(screen.getByTestId('node-singbox-spec-view')).not.toHaveTextContent('127.0.0.1:9090');
    expect(screen.getByTestId('node-singbox-spec-view')).not.toHaveTextContent(
      'missing with_v2ray_api / with_clash_api',
    );
    expect(screen.getByTestId('singbox-spec-telemetry-note')).toHaveTextContent(
      'not active in the current sing-box config',
    );
    specRender.unmount();

    const tel = renderWithProviders(
      <NodeTelemetryTab
        detail={{ ...baseDetail, node: disabledCfgNode }}
        points={buildMockTimeseries(1, '24h').points}
        range="24h"
        onRangeChange={vi.fn()}
        loading={false}
      />,
    );
    render(tel.wrapper);
    expect(screen.queryByText('Active Users')).not.toBeInTheDocument();
    expect(screen.getByText(/not active in the current sing-box config/i)).toBeInTheDocument();
    expect(screen.queryByText(/lacks with_v2ray_api and with_clash_api/i)).not.toBeInTheDocument();
  });

  it('shows Active Users chart on telemetry and overview tabs and loopback endpoints on spec view for singbox with v2ray_api', () => {
    const baseDetail = buildMockNodeDetail(1)!;
    const sbNode = makeNode({
      ...baseDetail.node,
      core_type: 'singbox',
      core_configured: true,
      core_running: true,
      last_core_version: '1.12.0',
      last_xray_version: '',
      installed_cores: [
        {
          type: 'singbox',
          available: true,
          version: '1.12.0',
          service_active: true,
          managed: true,
          build_tags: { known: true, has_v2ray_api: true, has_clash_api: true },
        },
      ],
      core_config: {
        log_level: 'warn',
        transit_port: 8444,
        transit_transport: 'vision',
        client_inbounds: [
          {
            tag: 'hy2-8443',
            protocol: 'hysteria2',
            port: 8443,
            tls_cert_file: '/etc/ssl/a.crt',
            tls_key_file: '/etc/ssl/a.key',
          },
        ],
      },
    });
    const detail = {
      ...baseDetail,
      node: sbNode,
      xray_status: {
        ...baseDetail.xray_status,
        xray_up: true,
        last_xray_version: '',
      },
    };
    const points = buildMockTimeseries(1, '24h').points;

    const tel = renderWithProviders(
      <NodeTelemetryTab
        detail={detail}
        points={points}
        range="24h"
        onRangeChange={vi.fn()}
        loading={false}
      />,
    );
    const { unmount } = render(tel.wrapper);
    expect(screen.getByText('Active Users')).toBeInTheDocument();
    unmount();

    const ov = renderWithProviders(<NodeOverviewTab detail={detail} />);
    const ovRender = render(ov.wrapper);
    expect(screen.getByText('Active Users')).toBeInTheDocument();
    ovRender.unmount();

    const spec = renderWithProviders(<NodeSingboxSpecView node={sbNode} />);
    render(spec.wrapper);
    expect(screen.getByTestId('singbox-stats-mode-badge')).toHaveTextContent('v2ray_api');
    expect(screen.getByTestId('node-singbox-spec-view')).toHaveTextContent('127.0.0.1:10085');
    expect(screen.getByTestId('node-singbox-spec-view')).toHaveTextContent('127.0.0.1:9090');
  });
});
