import { afterEach, describe, expect, it } from 'vitest';
import { buildMockNodeConfig, buildMockNodeDetail, buildMockNodeHostInfo } from '../fixturesNodeDetail';
import { buildMockTimeseries } from '../fixturesOps';
import { resetMockState } from '../handlers';
import {
  buildMockMetricsSummary,
  buildMockNodeMetricSummary,
  createMockNode,
  deleteMockNode,
  getMockNode,
  isMockNodeConfigured,
  listMockNodes,
  markMockNodeXrayInstalled,
  patchMockNode,
  switchMockNodeCore,
  updateMockNodeConfig,
} from '../nodeStore';

describe('MSW nodeStore', () => {
  afterEach(() => {
    resetMockState();
  });

  it('seeds a 4th agent-only node (standby-fi-04) and a 5th sing-box node (edge-nl-05)', () => {
    const nodes = listMockNodes();
    expect(nodes).toHaveLength(5);

    const standby = nodes.find((n) => n.name === 'standby-fi-04');
    expect(standby).toBeDefined();
    expect(standby?.core_type).toBe('none');
    expect(standby?.core_configured).toBe(false);
    expect(standby?.core_running).toBe(false);
    expect(standby?.public_ipv4).toBe('198.51.100.84');
    expect(standby?.public_ipv6).toBe('2001:db8::84');
    expect(standby?.installed_cores?.find((c) => c.type === 'xray')?.available).toBe(false);
    expect(standby?.installed_cores?.find((c) => c.type === 'haproxy')?.available).toBe(true);

    const singboxNode = nodes.find((n) => n.name === 'edge-nl-05');
    expect(singboxNode?.core_type).toBe('singbox');
    expect(singboxNode?.client_inbounds?.map((ib) => ib.tag)).toEqual([
      'anytls-443',
      'hy2-8443',
      'tuic-9443',
    ]);
    const sbDetail = buildMockNodeDetail(singboxNode!.id);
    expect(sbDetail?.chains.map((c) => c.name)).toEqual(['nl-hy2-direct']);

    const detail = buildMockNodeDetail(standby!.id);
    expect(detail?.xray_status.xray_up).toBe(false);
    expect(detail?.xray_status.last_xray_version).toBe('');
    expect(detail?.latest_metrics?.active_users).toBe(0);

    const cfg = buildMockNodeConfig(standby!.id);
    expect(cfg?.core_type).toBe('none');
    expect(cfg?.rendered_config).toBe('');
  });

  it('persists newly created agent-only nodes for detail, hostinfo, config, and metrics', () => {
    const created = createMockNode({
      name: 'fresh-nl-05',
      agent_addr: '10.250.0.5:9223',
      core_type: 'none',
      public_ipv4: '198.51.100.55',
      public_ipv6: '2001:db8::55',
      wg_ip: '10.250.0.5',
    });

    expect(created.id).toBe(6);
    expect(created.core_type).toBe('none');
    expect(created.core_configured).toBe(false);
    expect(created.core_running).toBe(false);
    expect(getMockNode(created.id)?.name).toBe('fresh-nl-05');
    expect(listMockNodes()).toHaveLength(6);

    const detail = buildMockNodeDetail(created.id);
    expect(detail?.node.name).toBe('fresh-nl-05');
    expect(detail?.xray_status.xray_up).toBe(false);
    expect(detail?.latest_metrics).not.toBeNull();

    const hostInfo = buildMockNodeHostInfo(created.id);
    expect(hostInfo?.interfaces[0]?.ipv4).toEqual(['198.51.100.55']);
    expect(hostInfo?.interfaces[0]?.ipv6).toEqual(['2001:db8::55']);

    const summary = buildMockMetricsSummary();
    expect(summary.nodes.find((m) => m.node_id === created.id)?.xray_up).toBe(false);
  });

  it('persists Xray install, core activation/deactivation, config updates, patch, and delete', () => {
    const installed = markMockNodeXrayInstalled(4, 'v25.6.0');
    expect(installed?.installed_cores?.find((c) => c.type === 'xray')).toMatchObject({
      available: true,
      version: '25.6.0',
      managed: true,
      service_active: false,
    });

    const activated = switchMockNodeCore(4, 'xray');
    expect(activated?.previousCoreType).toBe('none');
    expect(activated?.node.core_type).toBe('xray');
    expect(activated?.node.core_configured).toBe(true);
    expect(activated?.node.core_running).toBe(true);
    expect(activated?.node.last_core_version).toBe('25.6.0');
    expect(buildMockNodeDetail(4)?.xray_status.xray_up).toBe(true);
    expect(buildMockNodeConfig(4)?.rendered_config).toContain('"vless"');

    const cfgUpdated = updateMockNodeConfig(4, {
      config_mode: 'managed',
      core_config: { direct_port: 9444 },
    });
    expect(cfgUpdated?.core_config).toEqual({ direct_port: 9444 });

    const deactivated = switchMockNodeCore(4, 'none');
    expect(deactivated?.node.core_type).toBe('none');
    expect(deactivated?.node.core_configured).toBe(false);
    expect(deactivated?.node.core_running).toBe(false);
    expect(buildMockNodeDetail(4)?.xray_status.xray_up).toBe(false);

    const patched = patchMockNode(4, { host_label_base: 'FI Renamed' });
    expect(patched?.host_label_base).toBe('FI Renamed');

    expect(deleteMockNode(4)).toBe(true);
    expect(deleteMockNode(4)).toBe(false);
    expect(getMockNode(4)).toBeUndefined();
    expect(listMockNodes()).toHaveLength(4);
  });

  it('reconciles enabled and core_type patches and keeps agent-only timeseries zero-user / zero-xray-up', () => {
    const disabledCreated = createMockNode({
      name: 'disabled-xray-05',
      core_type: 'xray',
      enabled: false,
    });
    expect(disabledCreated.core_running).toBe(false);
    expect(buildMockNodeMetricSummary(disabledCreated).xray_up).toBe(false);
    expect(listMockNodes(false).map((n) => n.name)).toEqual(['disabled-xray-05']);

    const disabledNode1 = patchMockNode(1, { enabled: false });
    expect(disabledNode1?.core_running).toBe(false);
    expect(buildMockNodeMetricSummary(disabledNode1!).xray_up).toBe(false);

    const patchedToHaproxy = patchMockNode(4, { core_type: 'haproxy' });
    expect(patchedToHaproxy?.core_configured).toBe(true);
    expect(patchedToHaproxy?.core_running).toBe(true);
    expect(patchedToHaproxy?.installed_cores?.find((c) => c.type === 'haproxy')?.service_active).toBe(true);

    const standbyAfterReset = createMockNode({ name: 'agent-only-06', core_type: 'none' });
    const ts = buildMockTimeseries(standbyAfterReset.id, '1h', {
      baseNode: buildMockNodeMetricSummary(standbyAfterReset),
      coreConfigured: isMockNodeConfigured(standbyAfterReset),
    });
    expect(ts.points.every((p) => p.active_users === 0 && p.xray_up_ratio === 0)).toBe(true);
  });
});
