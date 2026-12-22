import type { Page } from '@playwright/test';
import type { Schemas } from '../../src/api/types';
import { selectRadixOption, selectRadixOptionByLabel } from '../fixtures/radix-select';
import { buildCreateNodePayload, RFC_NODES, uniqueSuffix } from '../fixtures/test-data';
import { type ApiTestClient, apiSeed, expect, test } from '../fixtures/waygated-harness';

async function injectSessionCookies(page: Page, api: ApiTestClient): Promise<void> {
  await page.context().addCookies(api.toPlaywrightCookies());
}

function attachPageErrorGuards(page: Page): () => void {
  const pageErrors: string[] = [];
  const consoleErrors: string[] = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleErrors.push(msg.text());
  });
  return () => {
    expect(pageErrors, `Unexpected pageerror(s): ${pageErrors.join('; ')}`).toEqual([]);
    expect(consoleErrors, `Unexpected console.error(s): ${consoleErrors.join('; ')}`).toEqual([]);
  };
}

test.describe('Multiple Transit Inbounds & Per-Hop Selection (#296)', () => {
  test.setTimeout(90_000);

  test('serves concurrent xray -> xray (primary xhttp :8444) and sing-box -> xray (named sb-vision :8445) chains on one exit node, validates errors, and protects referenced inbound', async ({
    harness,
    api,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const sbEntry = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-entry-tr'),
      core_type: 'none',
      public_domain: 'sb-tr.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    const xrayExit = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('xray-exit-tr'),
      core_type: 'xray',
      public_domain: 'exit-tr.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
      reality_sni: 'xhttp-exit.example.com',
    });
    const xrayEntry = await api.post<Schemas['NodeDTO']>(
      '/api/v1/nodes',
      buildCreateNodePayload(harness.tertiaryAgentAddr, {
        name: uniqueSuffix('xray-entry-tr'),
        core_type: 'xray',
        public_domain: 'xray-entry-tr.example.com',
        public_ipv4: RFC_NODES.gamma.public_ipv4,
        public_ipv6: RFC_NODES.gamma.public_ipv6,
        wg_ip: RFC_NODES.gamma.wg_ip,
        reality_sni: 'xray-entry.example.com',
      }),
    );

    // Seed concurrent xray -> xray chain over primary xhttp (:8444) targeting the same Xray exit node.
    await api.post('/api/v1/chains', {
      name: uniqueSuffix('xray-to-xray-xhttp'),
      label: 'Xray Primary XHTTP',
      entry_port: 0,
      enabled: true,
      egress_mode: 'direct',
      hops: [
        { kind: 'node', node_id: xrayEntry.id },
        { kind: 'node', node_id: xrayExit.id, transit_family: 'ipv4' },
      ],
    });

    await injectSessionCookies(page, api);

    // Activate sing-box on sbEntry with BOTH Hysteria2 (:8443) and TUIC (:9443) client inbounds via real UI.
    await page.goto(`${harness.baseURL}/nodes/${sbEntry.id}?tab=core`);
    await page.getByTestId('activate-core-singbox').click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${sbEntry.id}/core/edit\\?driver=singbox`));
    await expect(page.getByTestId('singbox-transit-inbounds-section')).toBeVisible();
    await page.getByTestId('singbox-add-inbound-btn').click();
    await expect(page.getByTestId('singbox-inbound-drawer-form')).toBeVisible();
    await selectRadixOption(page, page.getByRole('combobox', { name: /^Protocol$/i }), 'tuic');
    await page.getByTestId('singbox-inbound-drawer-apply-btn').click();
    await expect(page.getByTestId('singbox-inbound-row-tuic-9443')).toBeVisible();
    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();

    // 1. Before adding a named transit inbound, Chain Builder must reject sing-box -> Xray (primary xhttp).
    await page.goto(`${harness.baseURL}/chains/new`);
    await page.locator('#chain-name-input').fill(uniqueSuffix('sb-xhttp-fail'));
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(xrayExit.id));
    await expect(page.getByText(/Routing graph valid/i)).toHaveCount(0);
    await expect(page.getByText(/xhttp/i).first()).toBeVisible();

    // 2. Add named transit inbound "sb-vision" (vision, :8445) on the Xray exit node.
    await page.goto(`${harness.baseURL}/nodes/${xrayExit.id}/core/edit`);
    await expect(page.getByRole('heading', { name: 'Configure Xray' })).toBeVisible();
    await page.getByTestId('xray-add-transit-inbound-btn').click();
    const drawer = page.getByTestId('transit-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await drawer.getByTestId('transit-inbound-tag-input').fill('sb-vision');
    await drawer.getByTestId('transit-inbound-port-input').fill('8445');
    await page.getByTestId('transit-inbound-drawer-apply-btn').click();

    const row = page.getByTestId('xray-transit-inbound-row-sb-vision');
    await expect(row).toBeVisible();
    await expect(row).toContainText(':8445');
    await expect(row).toContainText('vision');

    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${xrayExit.id}\\?tab=core`));
    const specCard = page.getByTestId('xray-transit-inbounds-spec-list');
    await expect(specCard).toBeVisible();
    await expect(specCard).toContainText('sb-vision');
    await expect(specCard).toContainText(':8445');

    // 3. Create sing-box -> Xray chain via realistic non-ideal operator order:
    //    (a) start with Xray exit at Hop 0, add sing-box at Hop 1, then SWAP hops (Move Hop 1 left) -> auto-selects sb-vision
    //    (b) change Hop 0 to xrayEntry and back to sbEntry -> auto-selects sb-vision on existing Hop 1
    //    (c) pick the 2nd sing-box Client Inbound (tuic-9443) and verify validation + reload persistence
    const chainName = uniqueSuffix('sb-to-xray-vision');
    await page.goto(`${harness.baseURL}/chains/new`);
    await page.locator('#chain-name-input').fill(chainName);
    await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayExit.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(sbEntry.id));

    // Swap hops: [xrayExit, sbEntry] -> [sbEntry, xrayExit]
    await page.getByRole('button', { name: 'Move Hop 1 left' }).click();
    const transitSelect = page.locator('#hop-transit-inbound-1');
    await expect(transitSelect).toBeVisible();
    await expect(transitSelect).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Switching Hop 1 transit family wg0 -> ipv4 auto-selects sb-vision again.
    await selectRadixOption(page, page.locator('#hop-transit-1'), 'wg0');
    await expect(transitSelect).toHaveCount(0);
    await selectRadixOption(page, page.locator('#hop-transit-1'), 'ipv4');
    await expect(transitSelect).toBeVisible();
    await expect(transitSelect).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Change Hop 0 to xrayEntry (resets transit inbound choice cleanly), then change Hop 0 back to sbEntry -> re-auto-selects sb-vision
    await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayEntry.id));
    await selectRadixOptionByLabel(page, transitSelect, /Primary/i);
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await expect(transitSelect).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Switching back to Auto ('') resolves to compatible sb-vision and stays valid (#305).
    await selectRadixOptionByLabel(page, transitSelect, /Auto/i);
    await expect(page.getByTestId('hop-transit-inbound-auto-resolved-1')).toContainText('sb-vision');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Switch back to sb-vision, select 2nd Client Inbound (tuic-9443) on sing-box, save, and reload to confirm persistence.
    await selectRadixOption(page, transitSelect, 'sb-vision');
    await selectRadixOption(page, page.locator('#chain-client-inbound-select'), 'tuic-9443');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();
    await page.getByRole('button', { name: 'Save to plan' }).click();
    await expect(page).toHaveURL(/\/chains\/\d+/);
    await page.reload();
    await expect(page.locator('#hop-transit-inbound-1')).toContainText('sb-vision');
    await expect(page.locator('#chain-client-inbound-select')).toContainText('tuic-9443');

    // 4. Verify rendered Xray exit config hosts BOTH primary xhttp (:8444) AND named transit-sb-vision (:8445) concurrently.
    const exitCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${xrayExit.id}/config`);
    const parsedExit = JSON.parse(exitCfgRes.rendered_config || '{}') as {
      inbounds?: Array<{ tag?: string; port?: number; streamSettings?: { network?: string } }>;
    };
    const primaryInb = parsedExit.inbounds?.find(
      (inb) => (inb.tag === 'transit' || inb.tag === 'transit-v4') && inb.port === 8444,
    );
    const namedInb = parsedExit.inbounds?.find(
      (inb) => inb.tag?.startsWith('transit-sb-vision') && inb.port === 8445,
    );
    expect(primaryInb?.streamSettings?.network).toBe('xhttp');
    expect(namedInb?.streamSettings?.network).toBe('tcp');

    // 5. Verify delete button is blocked (aria-disabled) on Xray exit node while referenced by the saved chain.
    await page.goto(`${harness.baseURL}/nodes/${xrayExit.id}/core/edit`);
    await expect(page.getByTestId('xray-transit-inbound-delete-sb-vision')).toHaveAttribute(
      'aria-disabled',
      'true',
    );

    assertNoErrors();
  });

  test('creates a compatible transit inbound in one click and saves sing-box -> xray in Auto mode (#305)', async ({
    harness,
    api,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const sbEntry = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-entry-auto'),
      core_type: 'none',
      public_domain: 'sb-auto.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
    });
    const xrayExit = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('xray-exit-auto'),
      core_type: 'xray',
      public_domain: 'exit-auto.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
      reality_sni: 'xhttp-auto.example.com',
    });

    await injectSessionCookies(page, api);

    // Activate sing-box on sbEntry via UI.
    await page.goto(`${harness.baseURL}/nodes/${sbEntry.id}?tab=core`);
    await page.getByTestId('activate-core-singbox').click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${sbEntry.id}/core/edit\\?driver=singbox`));
    await page.getByRole('button', { name: /Activate & Apply|Save & Apply/i }).click();
    await expect(page.getByTestId('node-singbox-spec-view')).toBeVisible();

    // Open Chain Builder for sing-box -> Xray (only primary xhttp exists).
    const chainName = uniqueSuffix('sb-auto-grpc');
    await page.goto(`${harness.baseURL}/chains/new`);
    await page.locator('#chain-name-input').fill(chainName);
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(xrayExit.id));

    await expect(page.getByText(/Routing graph valid/i)).toHaveCount(0);
    const createBtn = page.getByTestId('hop-create-compatible-transit-1');
    await expect(createBtn).toBeVisible();
    await createBtn.click();

    // Auto mode immediately resolves to newly created sb-grpc on :8445 and validates the graph.
    await expect(page.getByTestId('hop-transit-inbound-auto-resolved-1')).toContainText('sb-grpc');
    await expect(page.getByTestId('hop-transit-inbound-auto-resolved-1')).toContainText('grpc');
    await expect(page.getByTestId('hop-transit-inbound-auto-resolved-1')).toContainText(':8445');
    await expect(page.getByTestId('hop-create-compatible-transit-1')).toHaveCount(0);
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    // Save in Auto mode (transit_inbound_tag === ""), reload, and confirm both UI and rendered configs match.
    await page.getByRole('button', { name: 'Save to plan' }).click();
    await expect(page).toHaveURL(/\/chains\/\d+/);
    const chainId = page.url().match(/\/chains\/(\d+)/)?.[1];
    expect(chainId).toBeTruthy();

    await page.reload();
    await expect(page.getByTestId('hop-transit-inbound-auto-resolved-1')).toContainText('sb-grpc');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

    const savedChain = await api.get<{ hops: Array<{ transit_inbound_tag: string }> }>(
      `/api/v1/chains/${chainId}`,
    );
    expect(savedChain.hops[1]?.transit_inbound_tag).toBe('');

    const exitCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${xrayExit.id}/config`);
    const parsedExit = JSON.parse(exitCfgRes.rendered_config || '{}') as {
      inbounds?: Array<{ tag?: string; port?: number; streamSettings?: { network?: string } }>;
    };
    const namedGrpc = parsedExit.inbounds?.find(
      (inb) => inb.tag?.startsWith('transit-sb-grpc') && inb.port === 8445,
    );
    expect(namedGrpc?.streamSettings?.network).toBe('grpc');

    const sbCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${sbEntry.id}/config`);
    const parsedSb = JSON.parse(sbCfgRes.rendered_config || '{}') as {
      outbounds?: Array<{ server_port?: number; transport?: { type?: string } }>;
    };
    const hopOut = parsedSb.outbounds?.find((out) => out.server_port === 8445);
    expect(hopOut?.transport?.type).toBe('grpc');

    assertNoErrors();
  });

  test('configures backup transit inbound on xray -> xray chain, emits balanced Xray configs, protects deletion, and reports DEGRADED probe failover (#306)', async ({
    harness,
    api,
    mockAgent,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const xrayEntry = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('xray-entry-fb'),
      core_type: 'xray',
      public_domain: 'xray-entry-fb.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
      reality_sni: 'entry-fb.example.com',
    });
    const xrayExit = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('xray-exit-fb'),
      core_type: 'xray',
      public_domain: 'exit-fb.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
      reality_sni: 'exit-fb.example.com',
      core_config: {
        transit_transport: 'xhttp',
        transit_port: 8444,
        transit_inbounds: [
          {
            tag: 'ws-cdn',
            port: 8445,
            transport: 'ws',
            security_mode: 'none',
            cdn_host: 'cdn-backup.example.com',
            cdn_port: 443,
          },
        ],
      },
    });

    await injectSessionCookies(page, api);

    try {
      await mockAgent.setOptions({
        coreType: 'xray',
        failProbe: false,
        failProbePorts: [],
        stallPayloadBytes: 0,
        stallPayloadPorts: [],
        rttMs: 21,
      });

      const chainName = uniqueSuffix('xray-backup-ws');
      await page.goto(`${harness.baseURL}/chains/new`);
      await page.locator('#chain-name-input').fill(chainName);
      await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayEntry.id));
      await page.getByRole('button', { name: /Add hop/i }).click();
      await selectRadixOption(page, page.locator('#hop-target-1'), String(xrayExit.id));

      const backupSelect = page.locator('#hop-fallback-transit-inbound-1');
      await expect(backupSelect).toBeVisible();
      await selectRadixOption(page, backupSelect, 'ws-cdn');
      await expect(backupSelect).toContainText('ws-cdn');
      await expect(page.getByText(/Routing graph valid/i)).toBeVisible();

      await page.getByRole('button', { name: 'Save to plan' }).click();
      await expect(page).toHaveURL(/\/chains\/\d+/);
      const chainId = page.url().match(/\/chains\/(\d+)/)?.[1];
      expect(chainId).toBeTruthy();

      await page.reload();
      await expect(page.locator('#hop-fallback-transit-inbound-1')).toContainText('ws-cdn');

      // Verify exit node hosts primary (:8444) and backup transit-ws-cdn (:8445) sharing one transit UUID.
      const exitCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${xrayExit.id}/config`);
      const parsedExit = JSON.parse(exitCfgRes.rendered_config || '{}') as {
        inbounds?: Array<{
          tag?: string;
          port?: number;
          settings?: { clients?: Array<{ id?: string }> };
        }>;
      };
      const primaryInb = parsedExit.inbounds?.find(
        (inb) => (inb.tag === 'transit' || inb.tag === 'transit-v4') && inb.port === 8444,
      );
      const backupInb = parsedExit.inbounds?.find(
        (inb) => inb.tag?.startsWith('transit-ws-cdn') && inb.port === 8445,
      );
      expect(primaryInb).toBeTruthy();
      expect(backupInb).toBeTruthy();
      const priUuid = primaryInb?.settings?.clients?.[0]?.id;
      const fbUuid = backupInb?.settings?.clients?.[0]?.id;
      expect(priUuid).toBeTruthy();
      expect(fbUuid).toBe(priUuid);

      // Verify entry node emits prefix-free -pri / -fb outbounds, balancer with fallbackTag, and observatory.
      const entryCfgRes = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${xrayEntry.id}/config`);
      const parsedEntry = JSON.parse(entryCfgRes.rendered_config || '{}') as {
        outbounds?: Array<{
          tag?: string;
          settings?: { vnext?: Array<{ address?: string; port?: number }> };
        }>;
        routing?: { balancers?: Array<{ tag?: string; selector?: string[]; fallbackTag?: string }> };
        observatory?: { subjectSelector?: string[] };
      };
      const priTag = `hop-c${chainId}-h1-pri`;
      const fbTag = `hop-c${chainId}-h1-fb`;
      const priOut = parsedEntry.outbounds?.find((out) => out.tag === priTag);
      const fbOut = parsedEntry.outbounds?.find((out) => out.tag === fbTag);
      expect(priOut?.settings?.vnext?.[0]?.port).toBe(8444);
      expect(fbOut?.settings?.vnext?.[0]?.address).toBe('cdn-backup.example.com');
      expect(fbOut?.settings?.vnext?.[0]?.port).toBe(443);
      const balancer = parsedEntry.routing?.balancers?.find((b) => b.tag === `bal-c${chainId}-h1`);
      expect(balancer?.selector).toEqual([priTag]);
      expect(balancer?.fallbackTag).toBe(fbTag);
      expect(parsedEntry.observatory?.subjectSelector).toContain(priTag);
      expect(parsedEntry.observatory?.subjectSelector).not.toContain(fbTag);

      // Verify deletion guard blocks removing ws-cdn while referenced as fallback_transit_inbound_tag.
      await page.goto(`${harness.baseURL}/nodes/${xrayExit.id}/core/edit`);
      await expect(page.getByTestId('xray-transit-inbound-delete-ws-cdn')).toHaveAttribute(
        'aria-disabled',
        'true',
      );

      // Live handshake failover probe reports DEGRADED with primary -> ws-cdn.
      await mockAgent.setOptions({ failProbePorts: [8444] });
      await page.goto(`${harness.baseURL}/chains/${chainId}`);
      await page.getByRole('button', { name: 'Probe Chain' }).click();
      await expect(page.getByText('DEGRADED').first()).toBeVisible();
      await expect(page.getByText(/primary → ws-cdn/).first()).toBeVisible();

      // Live #304 payload-stall failover probe also reports DEGRADED when :8444 stalls and backup passes.
      await mockAgent.setOptions({ failProbePorts: [], stallPayloadBytes: 16384, stallPayloadPorts: [8444] });
      await page.getByTestId('chain-payload-probe-toggle').click();
      await page.getByRole('button', { name: 'Probe Chain' }).click();
      await expect(page.getByText('DEGRADED').first()).toBeVisible();
      await expect(page.getByText(/payload transfer stalled/i).first()).toBeVisible();
      await expect(page.getByText(/primary failed.*using fallback ws-cdn/i).first()).toBeVisible();
    } finally {
      await mockAgent.setOptions({
        failProbe: false,
        failProbePorts: [],
        stallPayloadBytes: 0,
        stallPayloadPorts: [],
      });
    }

    assertNoErrors();
  });

  test('configures anytls transit inbound on sing-box exit, allows sing-box -> sing-box, and rejects xray -> sing-box (#307)', async ({
    harness,
    api,
    resetState,
    page,
  }) => {
    await resetState();
    const assertNoErrors = attachPageErrorGuards(page);
    await page.setViewportSize({ width: 1440, height: 900 });

    const sbEntry = await apiSeed.createNode(api, harness.agentAddr, {
      name: uniqueSuffix('sb-entry-at'),
      core_type: 'singbox',
      public_domain: 'sb-entry-at.example.com',
      public_ipv4: RFC_NODES.alpha.public_ipv4,
      public_ipv6: RFC_NODES.alpha.public_ipv6,
      wg_ip: RFC_NODES.alpha.wg_ip,
      core_config: {
        transit_port: 8444,
        transit_transport: 'vision',
        client_inbounds: [
          {
            tag: 'hy2-8443',
            protocol: 'hysteria2',
            port: 8443,
            security_mode: 'tls',
            tls_cert_file: '/etc/sing-box/cert.pem',
            tls_key_file: '/etc/sing-box/key.pem',
          },
        ],
      },
    });
    const sbExit = await apiSeed.createNode(api, harness.secondaryAgentAddr, {
      name: uniqueSuffix('sb-exit-at'),
      core_type: 'singbox',
      public_domain: 'sb-exit-at.example.com',
      public_ipv4: RFC_NODES.beta.public_ipv4,
      public_ipv6: RFC_NODES.beta.public_ipv6,
      wg_ip: RFC_NODES.beta.wg_ip,
      core_config: {
        transit_port: 8444,
        transit_transport: 'vision',
        client_inbounds: [
          {
            tag: 'hy2-8443',
            protocol: 'hysteria2',
            port: 8443,
            security_mode: 'tls',
            tls_cert_file: '/etc/sing-box/cert.pem',
            tls_key_file: '/etc/sing-box/key.pem',
          },
        ],
      },
    });
    const xrayEntry = await api.post<Schemas['NodeDTO']>(
      '/api/v1/nodes',
      buildCreateNodePayload(harness.tertiaryAgentAddr, {
        name: uniqueSuffix('xr-entry-at'),
        core_type: 'xray',
        public_domain: 'xr-entry-at.example.com',
        public_ipv4: RFC_NODES.gamma.public_ipv4,
        public_ipv6: RFC_NODES.gamma.public_ipv6,
        wg_ip: RFC_NODES.gamma.wg_ip,
        reality_sni: 'xr-entry-at.example.com',
      }),
    );

    await injectSessionCookies(page, api);

    // Add anytls transit inbound on sbExit via the Core Workbench UI.
    await page.goto(`${harness.baseURL}/nodes/${sbExit.id}/core/edit`);
    await page.getByTestId('singbox-add-transit-inbound-btn').click();
    const drawer = page.getByTestId('transit-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await drawer.getByTestId('transit-inbound-tag-input').fill('anytls-8445');
    await drawer.getByTestId('transit-inbound-port-input').fill('8445');
    await selectRadixOption(page, drawer.getByRole('combobox', { name: /^Protocol$/i }), 'anytls');
    await expect(drawer.getByTestId('transit-inbound-padding-scheme-input')).toBeVisible();
    await drawer.getByTestId('transit-inbound-padding-scheme-input').fill('stop=8\n0=30-30');
    await drawer.getByRole('textbox', { name: /cert/i }).first().fill('/etc/sing-box/cert.pem');
    await drawer.getByRole('textbox', { name: /key/i }).first().fill('/etc/sing-box/key.pem');
    await page.getByTestId('transit-inbound-drawer-apply-btn').click();

    await expect(page.getByTestId('singbox-transit-inbound-row-anytls-8445')).toContainText(/anytls/i);
    await page.getByRole('button', { name: 'Save & Apply' }).click();
    await expect(page).toHaveURL(new RegExp(`/nodes/${sbExit.id}\\?tab=core`));
    await expect(page.getByTestId('singbox-transit-inbounds-spec-list')).toContainText('anytls-8445');

    // Chain Builder allows sing-box -> sing-box over anytls-8445 and renders anytls inbound/outbound.
    await page.goto(`${harness.baseURL}/chains/new`);
    await page.locator('#chain-name-input').fill(uniqueSuffix('sb-sb-anytls'));
    await selectRadixOption(page, page.locator('#hop-target-0'), String(sbEntry.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(sbExit.id));
    await selectRadixOption(page, page.locator('#hop-transit-inbound-1'), 'anytls-8445');
    await expect(page.getByText(/Routing graph valid/i)).toBeVisible();
    await page.getByRole('button', { name: 'Save to plan' }).click();
    await expect(page).toHaveURL(/\/chains\/\d+/);
    const chainId = page.url().match(/\/chains\/(\d+)/)?.[1];
    expect(chainId).toBeTruthy();

    const entryCfg = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${sbEntry.id}/config`);
    const entryDoc = JSON.parse(entryCfg.rendered_config || '{}') as {
      outbounds?: Array<{ type?: string; server_port?: number; password?: string }>;
    };
    const anytlsOut = entryDoc.outbounds?.find((o) => o.type === 'anytls' && o.server_port === 8445);
    expect(anytlsOut).toBeTruthy();

    const exitCfg = await api.get<{ rendered_config?: string }>(`/api/v1/nodes/${sbExit.id}/config`);
    const exitDoc = JSON.parse(exitCfg.rendered_config || '{}') as {
      inbounds?: Array<{ type?: string; listen_port?: number; padding_scheme?: string[] }>;
      route?: { rules?: Array<{ auth_user?: string[]; outbound?: string }> };
    };
    const anytlsIn = exitDoc.inbounds?.find((i) => i.type === 'anytls' && i.listen_port === 8445);
    expect(anytlsIn?.padding_scheme).toEqual(['stop=8', '0=30-30']);
    const routeRule = exitDoc.route?.rules?.find((r) => r.auth_user?.includes(`transit-c${chainId}-h1`));
    expect(routeRule?.outbound).toBe('direct');

    // Chain Builder rejects xray -> sing-box over anytls-8445.
    await page.goto(`${harness.baseURL}/chains/new`);
    await page.locator('#chain-name-input').fill(uniqueSuffix('xr-sb-anytls-bad'));
    await selectRadixOption(page, page.locator('#hop-target-0'), String(xrayEntry.id));
    await page.getByRole('button', { name: /Add hop/i }).click();
    await selectRadixOption(page, page.locator('#hop-target-1'), String(sbExit.id));
    await selectRadixOption(page, page.locator('#hop-transit-inbound-1'), 'anytls-8445');
    await expect(page.getByText(/Routing graph valid/i)).toHaveCount(0);
    await expect(
      page
        .getByRole('alert')
        .filter({ hasText: /anytls/i })
        .first(),
    ).toBeVisible();

    assertNoErrors();
  });
});
