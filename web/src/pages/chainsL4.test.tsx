import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "../api/client";
import type { ChainDTO, CoreSpecDTO, GatewayDTO, NodeDTO } from "../api/types";
import { I18nProvider, translate, type TranslateFn } from "../i18n";
import { ChainPuzzleBuilder } from "./ChainPuzzleBuilder";
import { ChainsPage } from "./ChainsPage";
import { ChainFormModal, ChainRouteBuilderView, ChainsTableSection } from "./ChainsSections";
import {
  analyzeChainL4Topology,
  buildChainCreatePayload,
  createGatewayHopItem,
  createNodeHopItem,
  emptyChainForm,
  formatCoreTypeBadgeLabel,
  isDropInvalidForIndex,
  isHAProxySourceHop,
  resolveCoreCapabilities,
  tryAddEmptyNodeHop,
  tryAddPaletteBlock,
  tryMoveHop,
  tryUpdateHop,
  validateChainForm
} from "./chainsHelpers";

const stubApi = new WaygateApiClient({
  fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
});

const enT: TranslateFn = (key, vars) => translate("en", key, vars);

function makeNode(overrides: Partial<NodeDTO> & Pick<NodeDTO, "id" | "name">): NodeDTO {
  return {
    agent_addr: "10.250.0.10:9223",
    core_type: "xray",
    public_ipv4: "198.51.100.10",
    public_ipv6: "2001:db8::10",
    public_domain: "node.example.com",
    publish_ipv6: true,
    wg_ip: "10.250.0.10",
    reality_mode: "self_steal",
    reality_sni: "node.example.com",
    reality_dest: "",
    cover_tls_port: 8445,
    exit_sni_mux: false,
    behind_sni_mux: false,
    direct_port: 443,
    transit_port: 8444,
    reality_public_key: "pub-key-fixture",
    reality_short_id: "01020304",
    host_label_base: "Node",
    client_transport: "xhttp",
    transit_transport: "vision",
    ip_provider_id: null,
    ip_provider_meta: {},
    dns_provider_id: null,
    dns_provider_meta: {},
    enabled: true,
    last_seen_at: "2026-05-01T12:00:00Z",
    last_xray_version: "25.3.6",
    last_core_version: "25.3.6",
    last_config_hash: "a1b2c3d4e5f600112233",
    last_error: "",
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T12:00:00Z",
    ...overrides
  };
}

const HA_EDGE_NODE = makeNode({
  id: 101,
  name: "edge-ha-1",
  core_type: "haproxy",
  agent_addr: "10.250.0.101:9223",
  public_ipv4: "198.51.100.101",
  public_ipv6: "2001:db8::101",
  wg_ip: "10.250.0.101",
  last_xray_version: "",
  last_core_version: "3.0.8"
});

const HA_RELAY_NODE = makeNode({
  id: 102,
  name: "relay-ha-2",
  core_type: "haproxy",
  agent_addr: "10.250.0.102:9223",
  public_ipv4: "198.51.100.102",
  public_ipv6: "2001:db8::102",
  wg_ip: "10.250.0.102",
  last_xray_version: "",
  last_core_version: "3.0.8"
});

const XRAY_TERM_NODE = makeNode({
  id: 201,
  name: "exit-xray-1",
  core_type: "xray",
  agent_addr: "10.250.0.201:9223",
  public_ipv4: "203.0.113.201",
  public_ipv6: "2001:db8::201",
  wg_ip: "10.250.0.201"
});

const XRAY_SECOND_NODE = makeNode({
  id: 202,
  name: "exit-xray-2",
  core_type: undefined,
  agent_addr: "10.250.0.202:9223",
  public_ipv4: "203.0.113.202",
  public_ipv6: "2001:db8::202",
  wg_ip: "10.250.0.202"
});

const SAMPLE_GATEWAY: GatewayDTO = {
  id: 301,
  name: "nl-socks-gw",
  protocol: "socks",
  summary: { protocol: "socks", host: "192.0.2.50", port: 1080 },
  last_probe_ok: true,
  last_probe_rtt_ms: 24,
  last_probe_egress_ip: "192.0.2.50",
  last_probe_at: "2026-05-01T12:00:00Z",
  last_probe_error: "",
  created_at: "2026-04-01T00:00:00Z",
  updated_at: "2026-05-01T12:00:00Z"
};

const ALL_NODES = [HA_EDGE_NODE, HA_RELAY_NODE, XRAY_TERM_NODE, XRAY_SECOND_NODE];

const SAMPLE_CORES: CoreSpecDTO[] = [
  {
    type: "xray",
    display_name: "Xray (VLESS)",
    config_format: "json",
    template_format: "json",
    capabilities: {
      supports_client_termination: true,
      supports_l4_passthrough: false,
      supports_live_user_sync: true,
      supports_traffic_stats: true,
      supports_graceful_reload: false,
      supports_raw_template: true
    },
    default_config: {},
    fields: []
  },
  {
    type: "haproxy",
    display_name: "HAProxy (L4)",
    config_format: "haproxy",
    template_format: "json",
    capabilities: {
      supports_client_termination: false,
      supports_l4_passthrough: true,
      supports_live_user_sync: false,
      supports_traffic_stats: false,
      supports_graceful_reload: true,
      supports_raw_template: true
    },
    default_config: {},
    fields: []
  },
  {
    type: "sing-box",
    display_name: "sing-box Core",
    config_format: "json",
    template_format: "json",
    capabilities: {
      supports_client_termination: true,
      supports_l4_passthrough: false,
      supports_live_user_sync: true,
      supports_traffic_stats: true,
      supports_graceful_reload: true,
      supports_raw_template: true
    },
    default_config: {},
    fields: []
  }
];

describe("Multi-Core L4 Passthrough in ChainPuzzleBuilder and Chains UI (#151)", () => {
  it("renders explicit HAProxy L4, Xray VLESS, and dynamic core type badges in builder and chains table", () => {
    expect(formatCoreTypeBadgeLabel("haproxy", "en", SAMPLE_CORES)).toBe("HAProxy L4");
    expect(formatCoreTypeBadgeLabel("xray", "en", SAMPLE_CORES)).toBe("Xray VLESS");
    expect(formatCoreTypeBadgeLabel("sing-box", "en", SAMPLE_CORES)).toBe("sing-box Core");
    expect(resolveCoreCapabilities("sing-box", SAMPLE_CORES)).toEqual({
      supportsClientTermination: true,
      supportsL4Passthrough: false
    });

    const l4Chain: ChainDTO = {
      id: 91,
      name: "ha-to-xray",
      label: "L4 Edge -> Xray Exit",
      entry_port: 443,
      egress_mode: "direct",
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 901,
          hop_order: 0,
          kind: "node",
          node_id: HA_EDGE_NODE.id,
          node_name: HA_EDGE_NODE.name,
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: ""
        },
        {
          id: 902,
          hop_order: 1,
          kind: "node",
          node_id: XRAY_TERM_NODE.id,
          node_name: XRAY_TERM_NODE.name,
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv6",
          transit_uuid: "11111111-2222-4333-8444-555555555555"
        }
      ],
      created_at: "2026-05-01T00:00:00Z",
      updated_at: "2026-05-01T00:00:00Z"
    };

    const tableHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ChainsTableSection
          chains={[l4Chain]}
          nodes={ALL_NODES}
          cores={SAMPLE_CORES}
          gateways={[SAMPLE_GATEWAY]}
          loading={false}
          busyKey={null}
          probingIds={new Set()}
          probeResults={{}}
          onRefresh={() => undefined}
          onCreate={() => undefined}
          onProbe={() => undefined}
          onClearProbe={() => undefined}
          onEdit={() => undefined}
          onDelete={() => undefined}
        />
      </I18nProvider>
    );

    expect(tableHtml).toContain('data-core-badge="haproxy"');
    expect(tableHtml).toContain('data-core-badge="xray"');
    expect(tableHtml).toContain(">HAProxy L4<");
    expect(tableHtml).toContain(">Xray VLESS<");
    expect(tableHtml).toContain('data-l4-passthrough-summary="true"');
    expect(tableHtml).toContain("L4 Passthrough -&gt; exit-xray-1");

    const customNode = makeNode({ id: 205, name: "sb-exit", core_type: "sing-box" });
    const customForm = emptyChainForm();
    customForm.name = "ha-to-sb";
    customForm.hops = [
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4"),
      createNodeHopItem(String(customNode.id), "ipv6")
    ];

    const builderHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ChainPuzzleBuilder
          form={customForm}
          nodes={[HA_EDGE_NODE, customNode]}
          gateways={[SAMPLE_GATEWAY]}
          cores={SAMPLE_CORES}
          onChange={() => undefined}
        />
      </I18nProvider>
    );

    expect(builderHtml).toContain('data-core-badge="haproxy"');
    expect(builderHtml).toContain('data-core-badge="sing-box"');
    expect(builderHtml).toContain(">HAProxy L4<");
    expect(builderHtml).toContain(">sing-box Core<");
  });

  it("defaults HAProxy -> Xray and HAProxy -> HAProxy edges to recommended IPv6 while keeping IPv4/wg0 selectable and displaying L4 passthrough notice", () => {
    // 1. Building HAProxy -> HAProxy -> Xray via palette clicks defaults both L4 edges to ipv6
    let draft = emptyChainForm();
    draft.name = "ha-ha-xray";

    const step1 = tryAddPaletteBlock(
      draft,
      "node",
      String(HA_EDGE_NODE.id),
      undefined,
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(step1.ok).toBe(true);
    draft = step1.form;

    const step2 = tryAddPaletteBlock(
      draft,
      "node",
      String(HA_RELAY_NODE.id),
      undefined,
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(step2.ok).toBe(true);
    draft = step2.form;
    expect(draft.hops[1]?.transit_family).toBe("ipv6");

    const step3 = tryAddPaletteBlock(
      draft,
      "node",
      String(XRAY_TERM_NODE.id),
      undefined,
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(step3.ok).toBe(true);
    draft = step3.form;
    expect(draft.hops[2]?.transit_family).toBe("ipv6");

    expect(isHAProxySourceHop(draft.hops, 1, ALL_NODES, SAMPLE_CORES)).toBe(true);
    expect(isHAProxySourceHop(draft.hops, 2, ALL_NODES, SAMPLE_CORES)).toBe(true);
    expect(
      validateChainForm(draft, enT, { nodes: ALL_NODES, lang: "en", cores: SAMPLE_CORES })
    ).toBeNull();

    // 2. Empty hop added after HAProxy also defaults to ipv6
    const emptyAfterHa = tryAddEmptyNodeHop(step1.form, ALL_NODES, SAMPLE_CORES);
    expect(emptyAfterHa.ok).toBe(true);
    expect(emptyAfterHa.form.hops[1]?.transit_family).toBe("ipv6");

    // 3. Swapping hop 0 from Xray to HAProxy auto-defaults hop 1 from ipv4 to ipv6
    const xrayThenXray = emptyChainForm();
    xrayThenXray.hops = [
      createNodeHopItem(String(XRAY_SECOND_NODE.id), "ipv4"),
      createNodeHopItem(String(XRAY_TERM_NODE.id), "ipv4")
    ];
    const swappedToHa = tryUpdateHop(
      xrayThenXray,
      0,
      { ...xrayThenXray.hops[0], node_id: String(HA_EDGE_NODE.id) },
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(swappedToHa.ok).toBe(true);
    expect(swappedToHa.form.hops[1]?.transit_family).toBe("ipv6");
    expect(swappedToHa.noticeMessage).toContain("IPv6");

    // 4. Operator can still select IPv4 or wg0 on HAProxy -> Xray edge without being overridden
    const switchedToIpv4 = tryUpdateHop(
      swappedToHa.form,
      1,
      { ...swappedToHa.form.hops[1], transit_family: "ipv4" },
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(switchedToIpv4.ok).toBe(true);
    expect(switchedToIpv4.form.hops[1]?.transit_family).toBe("ipv4");

    const switchedToWg0 = tryUpdateHop(
      swappedToHa.form,
      1,
      { ...swappedToHa.form.hops[1], transit_family: "wg0" },
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(switchedToWg0.ok).toBe(true);
    expect(switchedToWg0.form.hops[1]?.transit_family).toBe("wg0");

    // 5. Moving hop 0 Xray after HAProxy defaults shifted edge to ipv6
    const xrBeforeHa = emptyChainForm();
    xrBeforeHa.hops = [
      createNodeHopItem(String(XRAY_TERM_NODE.id), "ipv4"),
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4")
    ];
    const movedHaFirst = tryMoveHop(xrBeforeHa, 0, 1, ALL_NODES, "en", SAMPLE_CORES);
    expect(movedHaFirst.ok).toBe(true);
    expect(movedHaFirst.form.hops[1]?.transit_family).toBe("ipv6");

    // 6. Render EN and RU builder views verifying recommended IPv6 highlight + passthrough notice
    const enHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ChainPuzzleBuilder
          form={draft}
          nodes={ALL_NODES}
          gateways={[SAMPLE_GATEWAY]}
          cores={SAMPLE_CORES}
          onChange={() => undefined}
        />
      </I18nProvider>
    );

    expect(enHtml).toContain('data-l4-edge="true"');
    expect(enHtml).toContain('data-recommended-family="ipv6"');
    expect(enHtml).toContain('data-recommended-transit="ipv6"');
    expect(enHtml).toContain("IPv6 · Recommended");
    expect(enHtml).toContain("IPv6 (Recommended)");
    expect(enHtml).toContain("IPv4");
    expect(enHtml).toContain("WireGuard (wg0)");
    expect(enHtml).toContain('data-l4-passthrough-notice="true"');
    expect(enHtml).toContain(
      "L4 Passthrough: VLESS/REALITY encryption and traffic accounting run on hop &quot;exit-xray-1&quot; (#3)."
    );
    expect(enHtml).toContain('data-terminating-hop="true"');

    const ruHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ChainPuzzleBuilder
          form={draft}
          nodes={ALL_NODES}
          gateways={[SAMPLE_GATEWAY]}
          cores={SAMPLE_CORES}
          onChange={() => undefined}
        />
      </I18nProvider>
    );

    expect(ruHtml).toContain("IPv6 · Рекомендуется");
    expect(ruHtml).toContain("IPv6 (Рекомендуется)");
    expect(ruHtml).toContain(
      "L4 Passthrough: шифрование VLESS/REALITY и учёт трафика выполняются на узле «exit-xray-1» (#3)."
    );

    // 7. When operator switches HAProxy -> Xray edge to ipv4, hint stays visible
    const ipv4OverrideHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ChainPuzzleBuilder
          form={switchedToIpv4.form}
          nodes={ALL_NODES}
          gateways={[SAMPLE_GATEWAY]}
          cores={SAMPLE_CORES}
          onChange={() => undefined}
        />
      </I18nProvider>
    );
    expect(ipv4OverrideHtml).toContain("IPv6 is recommended for HAProxy L4 passthrough");
  });

  it("enforces fail-closed UI validation for HAProxy-only, HAProxy-last, HAProxy-after-Xray, and HAProxy -> Gateway chains", () => {
    // 1. HAProxy-only (no terminating Xray hop)
    const haOnly = emptyChainForm();
    haOnly.name = "ha-only";
    haOnly.hops = [createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4")];

    const haOnlyAnalysis = analyzeChainL4Topology(haOnly.hops, ALL_NODES, SAMPLE_CORES, "en");
    expect(haOnlyAnalysis.error?.code).toBe("no_terminating_xray");
    expect(
      validateChainForm(haOnly, enT, { nodes: ALL_NODES, lang: "en", cores: SAMPLE_CORES })
    ).toContain("Xray VLESS terminating hop");

    // 2. HAProxy -> HAProxy (still no Xray terminating hop)
    const haHaOnly = emptyChainForm();
    haHaOnly.name = "ha-ha-only";
    haHaOnly.hops = [
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4"),
      createNodeHopItem(String(HA_RELAY_NODE.id), "ipv6")
    ];
    expect(
      analyzeChainL4Topology(haHaOnly.hops, ALL_NODES, SAMPLE_CORES, "en").error?.code
    ).toBe("no_terminating_xray");

    // 3. HAProxy-last ([Xray, HAProxy])
    const haLast = emptyChainForm();
    haLast.name = "xray-then-ha";
    haLast.hops = [
      createNodeHopItem(String(XRAY_TERM_NODE.id), "ipv4"),
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4")
    ];
    const haLastAnalysis = analyzeChainL4Topology(haLast.hops, ALL_NODES, SAMPLE_CORES, "en");
    expect(haLastAnalysis.error?.code).toBe("finish_on_haproxy");
    expect(
      validateChainForm(haLast, enT, { nodes: ALL_NODES, lang: "en", cores: SAMPLE_CORES })
    ).toContain("cannot finish on HAProxy L4");

    // 4. HAProxy placed after terminating Xray ([Xray, HAProxy, Xray])
    const haAfterXray = emptyChainForm();
    haAfterXray.name = "xray-ha-xray";
    haAfterXray.hops = [
      createNodeHopItem(String(XRAY_TERM_NODE.id), "ipv4"),
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4"),
      createNodeHopItem(String(XRAY_SECOND_NODE.id), "ipv6")
    ];
    expect(
      analyzeChainL4Topology(haAfterXray.hops, ALL_NODES, SAMPLE_CORES, "en").error?.code
    ).toBe("haproxy_after_terminating");

    // 5. HAProxy -> Gateway (both without Xray and with Xray after Gateway)
    const haThenGw = emptyChainForm();
    haThenGw.name = "ha-gw";
    haThenGw.hops = [
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4"),
      createGatewayHopItem(String(SAMPLE_GATEWAY.id))
    ];
    expect(
      analyzeChainL4Topology(haThenGw.hops, ALL_NODES, SAMPLE_CORES, "en").error?.code
    ).toBe("gateway_after_haproxy");
    expect(
      validateChainForm(haThenGw, enT, { nodes: ALL_NODES, lang: "en", cores: SAMPLE_CORES })
    ).toContain("without an Xray terminating hop");

    const haGwXray = emptyChainForm();
    haGwXray.name = "ha-gw-xray";
    haGwXray.hops = [
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4"),
      createGatewayHopItem(String(SAMPLE_GATEWAY.id)),
      createNodeHopItem(String(XRAY_TERM_NODE.id), "ipv4")
    ];
    expect(
      analyzeChainL4Topology(haGwXray.hops, ALL_NODES, SAMPLE_CORES, "en").error?.code
    ).toBe("gateway_after_haproxy");

    // 6. Palette & drag-drop reject placing gateway directly after HAProxy, while allowing after Xray
    const addGwAfterHa = tryAddPaletteBlock(
      haOnly,
      "gateway",
      String(SAMPLE_GATEWAY.id),
      undefined,
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(addGwAfterHa.ok).toBe(false);
    expect(addGwAfterHa.errorMessage).toContain("without an Xray terminating hop");

    expect(
      isDropInvalidForIndex(
        { source: "palette", kind: "gateway", id: String(SAMPLE_GATEWAY.id) },
        1,
        haOnly.hops,
        ALL_NODES,
        SAMPLE_CORES
      )
    ).toBe(true);

    const validHaToXray = emptyChainForm();
    validHaToXray.name = "ha-xray-valid";
    validHaToXray.hops = [
      createNodeHopItem(String(HA_EDGE_NODE.id), "ipv4"),
      createNodeHopItem(String(XRAY_TERM_NODE.id), "ipv6")
    ];
    expect(
      isDropInvalidForIndex(
        { source: "palette", kind: "gateway", id: String(SAMPLE_GATEWAY.id) },
        2,
        validHaToXray.hops,
        ALL_NODES,
        SAMPLE_CORES
      )
    ).toBe(false);

    const addGwAfterXray = tryAddPaletteBlock(
      validHaToXray,
      "gateway",
      String(SAMPLE_GATEWAY.id),
      undefined,
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(addGwAfterXray.ok).toBe(true);

    const addExitAfterGw = tryAddPaletteBlock(
      addGwAfterXray.form,
      "node",
      String(XRAY_SECOND_NODE.id),
      undefined,
      ALL_NODES,
      "en",
      SAMPLE_CORES
    );
    expect(addExitAfterGw.ok).toBe(true);
    expect(
      validateChainForm(addExitAfterGw.form, enT, {
        nodes: ALL_NODES,
        lang: "en",
        cores: SAMPLE_CORES
      })
    ).toBeNull();
    const payload = buildChainCreatePayload(addExitAfterGw.form);
    expect(payload.hops[1]?.transit_family).toBe("ipv6");

    // 7. Rendered ChainRouteBuilderView & ChainFormModal disable Save and display alert banners on invalid L4 chains
    const haOnlyBuilderHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ChainRouteBuilderView
          form={haOnly}
          nodes={ALL_NODES}
          gateways={[SAMPLE_GATEWAY]}
          cores={SAMPLE_CORES}
          saving={false}
          modalError={null}
          onChange={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(haOnlyBuilderHtml).toContain('data-l4-validation-error="no_terminating_xray"');
    expect(haOnlyBuilderHtml).toContain('data-hop-l4-error="finish_on_haproxy"');
    expect(haOnlyBuilderHtml).toMatch(/id="wg-chain-builder-save"[^>]*disabled=""/);

    const haLastRuModalHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ChainFormModal
          open={true}
          form={haLast}
          nodes={ALL_NODES}
          gateways={[SAMPLE_GATEWAY]}
          cores={SAMPLE_CORES}
          saving={false}
          modalError={null}
          onChange={() => undefined}
          onClose={() => undefined}
          onSubmit={() => undefined}
        />
      </I18nProvider>
    );
    expect(haLastRuModalHtml).toContain('data-l4-validation-error="finish_on_haproxy"');
    expect(haLastRuModalHtml).toContain("Нельзя завершать цепочку на HAProxy L4");
    expect(haLastRuModalHtml).toMatch(/type="submit"[^>]*disabled=""/);

    // 8. Valid HAProxy -> Xray enables Save button in ChainsPage edit view
    const validChainDto: ChainDTO = {
      id: 92,
      name: "ha-xray-valid",
      label: "HAProxy -> Xray",
      entry_port: 443,
      egress_mode: "direct",
      gateway_id: null,
      enabled: true,
      hops: [
        {
          id: 920,
          hop_order: 0,
          kind: "node",
          node_id: HA_EDGE_NODE.id,
          node_name: HA_EDGE_NODE.name,
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv4",
          transit_uuid: ""
        },
        {
          id: 921,
          hop_order: 1,
          kind: "node",
          node_id: XRAY_TERM_NODE.id,
          node_name: XRAY_TERM_NODE.name,
          gateway_id: null,
          gateway_name: "",
          transit_family: "ipv6",
          transit_uuid: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
        }
      ],
      created_at: "2026-05-01T00:00:00Z",
      updated_at: "2026-05-01T00:00:00Z"
    };

    const validPageHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ChainsPage
          api={stubApi}
          initialChains={[validChainDto]}
          initialNodes={ALL_NODES}
          initialGateways={[SAMPLE_GATEWAY]}
          initialCores={SAMPLE_CORES}
          initialEditingChain={validChainDto}
        />
      </I18nProvider>
    );
    expect(validPageHtml).not.toContain("data-l4-validation-error");
    expect(validPageHtml).toContain('data-l4-passthrough-notice="true"');
    expect(validPageHtml).not.toMatch(/id="wg-chain-builder-save"[^>]*disabled=""/);
  });
});
