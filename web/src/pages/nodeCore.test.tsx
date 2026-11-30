import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  CoreSpecDTO,
  NodeConfigPreviewDTO,
  NodeConfigSnapshotDTO,
  NodeConfigUpdateResponse,
  NodeConfigValidationDTO,
  NodeDTO,
  RealityKeypairDTO
} from "../api/types";
import { ToastProvider } from "../components/ToastProvider";
import { I18nProvider } from "../i18n";
import { NodeCoreConfigTab } from "./NodeCoreConfigTab";
import { NodeCoreDiffView } from "./NodeCoreDiffView";
import { NodeCoreForm } from "./NodeCoreForm";
import { NodeCoreJsonEditor } from "./NodeCoreJsonEditor";
import {
  buildSplitDiffRows,
  computeActiveHAProxyRoutes,
  computeLineDiff,
  formatJsonText,
  isJsonEditorMode,
  parseCoreConfigJsonText,
  resolveCoreDisplayName,
  resolveHAProxyFormValues,
  resolveXrayFormValues
} from "./nodeCoreHelpers";

const XRAY_SPEC: CoreSpecDTO = {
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
  default_config: { client_fingerprint: "firefox" },
  fields: []
};

const HAPROXY_SPEC: CoreSpecDTO = {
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
  default_config: { bind_ipv4: true, bind_ipv6: true, default_listen_port: 443 },
  fields: []
};

const XRAY_NODE: NodeDTO = {
  id: 1,
  name: "exit-eu-1",
  agent_addr: "10.250.0.2:9223",
  core_type: "xray",
  config_mode: "managed",
  core_config: {
    client_transport: "xhttp",
    transit_transport: "vision",
    client_fingerprint: "firefox",
    spider_x: "/",
    xhttp_path: "/xhttp",
    xhttp_mode: "stream-one",
    x_padding_bytes: "100-1000",
    reality_mode: "self_steal",
    reality_sni: "exit.example.com",
    cover_tls_port: 9443,
    direct_port: 8443,
    transit_port: 8444,
    short_ids: ["01020304"],
    domain_strategy: "AsIs",
    block_private_ips: "auto",
    xmux: { h_keep_alive_period: 30, max_concurrency: "16-32", max_connections: "0" },
    sockopt: {
      tcp_keep_alive_interval: 30,
      tcp_fast_open: true,
      accept_proxy_protocol: false
    },
    sniffing: { enabled: "true", dest_override: ["http", "tls"], route_only: false }
  },
  public_ipv4: "198.51.100.10",
  public_ipv6: "2001:db8::10",
  public_domain: "exit.example.com",
  publish_ipv6: true,
  wg_ip: "10.250.0.2",
  reality_mode: "self_steal",
  reality_sni: "exit.example.com",
  reality_dest: "",
  cover_tls_port: 9443,
  exit_sni_mux: false,
  behind_sni_mux: false,
  direct_port: 8443,
  transit_port: 8444,
  reality_public_key: "pub-fixture-key",
  reality_short_id: "01020304",
  host_label_base: "EU Exit",
  client_transport: "xhttp",
  transit_transport: "vision",
  ip_provider_id: null,
  ip_provider_meta: {},
  dns_provider_id: null,
  dns_provider_meta: {},
  enabled: true,
  last_seen_at: "2026-05-01T12:00:00Z",
  last_xray_version: "25.3.6",
  last_config_hash: "aaaa1111bbbb2222cccc3333",
  last_error: "",
  created_at: "2026-04-01T00:00:00Z",
  updated_at: "2026-05-01T12:00:00Z"
};

const HAPROXY_NODE: NodeDTO = {
  ...XRAY_NODE,
  id: 2,
  name: "edge-ha-1",
  agent_addr: "10.250.0.3:9223",
  core_type: "haproxy",
  config_mode: "managed",
  core_config: {
    bind_ipv4: true,
    bind_ipv6: true,
    default_listen_port: 443,
    sni_routing_mode: "always",
    send_proxy_v2: false,
    tcpka: true,
    splice_auto: true,
    dontlognull: true,
    tcplog: false,
    maxconn: 4096,
    timeout_connect_ms: 5000,
    timeout_client_sec: 300,
    timeout_server_sec: 300,
    timeout_tunnel_sec: 3600
  },
  public_ipv4: "198.51.100.20",
  public_ipv6: "2001:db8::20",
  public_domain: "edge.example.com",
  wg_ip: "10.250.0.3"
};

const SAMPLE_CHAINS: ChainDTO[] = [
  {
    id: 11,
    name: "ha-to-eu-v6",
    label: "Edge HA -> Exit EU",
    entry_port: 443,
    egress_mode: "direct",
    gateway_id: null,
    enabled: true,
    hops: [
      {
        id: 1,
        hop_order: 0,
        kind: "node",
        node_id: 2,
        node_name: "edge-ha-1",
        gateway_id: null,
        gateway_name: "",
        transit_family: "ipv4",
        transit_uuid: ""
      },
      {
        id: 2,
        hop_order: 1,
        kind: "node",
        node_id: 1,
        node_name: "exit-eu-1",
        gateway_id: null,
        gateway_name: "",
        transit_family: "ipv6",
        transit_uuid: "11111111-2222-4333-8444-555555555555"
      }
    ],
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T12:00:00Z"
  },
  {
    id: 12,
    name: "disabled-chain",
    label: "Disabled",
    entry_port: 8443,
    egress_mode: "direct",
    gateway_id: null,
    enabled: false,
    hops: [
      {
        id: 3,
        hop_order: 0,
        kind: "node",
        node_id: 2,
        node_name: "edge-ha-1",
        gateway_id: null,
        gateway_name: "",
        transit_family: "ipv4",
        transit_uuid: ""
      },
      {
        id: 4,
        hop_order: 1,
        kind: "node",
        node_id: 1,
        node_name: "exit-eu-1",
        gateway_id: null,
        gateway_name: "",
        transit_family: "ipv4",
        transit_uuid: "22222222-2222-4333-8444-555555555555"
      }
    ],
    created_at: "2026-04-01T00:00:00Z",
    updated_at: "2026-05-01T12:00:00Z"
  }
];

const SAMPLE_XRAY_RENDERED_MASKED = JSON.stringify(
  {
    log: { loglevel: "warning" },
    inbounds: [
      {
        tag: "client",
        port: 8443,
        streamSettings: {
          realitySettings: {
            privateKey: "[REDACTED]",
            shortIds: ["01020304"]
          }
        }
      }
    ]
  },
  null,
  2
);

const SAMPLE_XRAY_RENDERED_REVEALED = JSON.stringify(
  {
    log: { loglevel: "warning" },
    inbounds: [
      {
        tag: "client",
        port: 8443,
        streamSettings: {
          realitySettings: {
            privateKey: "fixture-revealed-private-key-test",
            shortIds: ["01020304"]
          }
        }
      }
    ]
  },
  null,
  2
);

const SAMPLE_XRAY_DEPLOYED_MASKED = JSON.stringify(
  {
    log: { loglevel: "info" },
    inbounds: [
      {
        tag: "client",
        port: 8443,
        streamSettings: {
          realitySettings: {
            privateKey: "[REDACTED]",
            shortIds: ["01020304"]
          }
        }
      }
    ]
  },
  null,
  2
);

const SAMPLE_XRAY_SNAPSHOT: NodeConfigSnapshotDTO = {
  node_id: 1,
  core_type: "xray",
  config_mode: "managed",
  core_config: XRAY_NODE.core_config ?? {},
  config_template: "",
  rendered_config: SAMPLE_XRAY_RENDERED_MASKED,
  deployed_config: SAMPLE_XRAY_DEPLOYED_MASKED,
  rendered_hash: "aaaa1111bbbb2222cccc3333dddd4444",
  deployed_hash: "eeee5555ffff6666aaaa7777bbbb8888",
  in_sync: false,
  secrets_masked: true
};

const SAMPLE_HAPROXY_RENDERED = `global
    maxconn 4096

defaults
    mode tcp
    option tcpka

frontend ft_port_443
    bind 0.0.0.0:443
    bind :::443 v6only
    mode tcp
    tcp-request inspect-delay 5s
    tcp-request content accept if { req_ssl_hello_type 1 }
    use_backend bk_chain_11 if { req.ssl_sni -i exit.example.com }
    default_backend bk_chain_11

backend bk_chain_11
    mode tcp
    server srv_exit-eu-1_c11 [2001:db8::10]:8443
`;

const SAMPLE_HAPROXY_SNAPSHOT: NodeConfigSnapshotDTO = {
  node_id: 2,
  core_type: "haproxy",
  config_mode: "managed",
  core_config: HAPROXY_NODE.core_config ?? {},
  config_template: "",
  rendered_config: SAMPLE_HAPROXY_RENDERED,
  deployed_config: SAMPLE_HAPROXY_RENDERED,
  rendered_hash: "1234567890abcdef1234567890abcdef",
  deployed_hash: "1234567890abcdef1234567890abcdef",
  in_sync: true,
  secrets_masked: true
};

interface StubNode {
  nodeType: number;
  tagName: string;
  nodeName: string;
  namespaceURI: string;
  ownerDocument: StubDoc;
  parentNode: StubNode | null;
  firstChild: StubNode | null;
  lastChild: StubNode | null;
  nextSibling: StubNode | null;
  previousSibling: StubNode | null;
  childNodes: StubNode[];
  nodeValue?: string;
  textContent?: string;
  id?: string;
  className?: string;
  type?: string;
  value?: string;
  defaultValue?: string;
  checked?: boolean;
  disabled?: boolean;
  style: Record<string, string>;
  attributes: Record<string, string>;
  listeners: Map<string, Set<(e: unknown) => void>>;
  addEventListener: (type: string, fn: (e: unknown) => void) => void;
  removeEventListener: (type: string, fn: (e: unknown) => void) => void;
  dispatchEvent: (event: {
    type: string;
    target?: unknown;
    currentTarget?: unknown;
    bubbles?: boolean;
  }) => boolean;
  appendChild: (child: StubNode) => StubNode;
  insertBefore: (child: StubNode, ref: StubNode | null) => StubNode;
  removeChild: (child: StubNode) => StubNode;
  setAttribute: (name: string, val: string) => void;
  removeAttribute: (name: string) => void;
  getAttribute: (name: string) => string | null;
  focus: () => void;
  blur: () => void;
  click: () => void;
  querySelectorAll: (sel: string) => StubNode[];
  contains: (other: StubNode | null) => boolean;
  closest: () => null;
}

interface StubDoc {
  nodeType: number;
  documentElement: { lang: string };
  body: StubNode;
  activeElement: StubNode | null;
  listeners: Map<string, Set<(e: unknown) => void>>;
  addEventListener: (type: string, fn: (e: unknown) => void) => void;
  removeEventListener: (type: string, fn: (e: unknown) => void) => void;
  createElement: (tag: string) => StubNode;
  createElementNS: (ns: string, tag: string) => StubNode;
  createTextNode: (text: string) => StubNode;
  createComment: (text: string) => StubNode;
  querySelectorAll: (sel: string) => StubNode[];
}

function createStubDocument(): StubDoc {
  const docListeners = new Map<string, Set<(e: unknown) => void>>();

  function linkChildren(parent: StubNode) {
    parent.firstChild = parent.childNodes[0] ?? null;
    parent.lastChild = parent.childNodes[parent.childNodes.length - 1] ?? null;
    for (let i = 0; i < parent.childNodes.length; i += 1) {
      const ch = parent.childNodes[i];
      ch.parentNode = parent;
      ch.previousSibling = i > 0 ? parent.childNodes[i - 1] : null;
      ch.nextSibling = i + 1 < parent.childNodes.length ? parent.childNodes[i + 1] : null;
    }
  }

  function makeNode(nodeType: number, tag: string, text = ""): StubNode {
    const node: StubNode = {
      nodeType,
      tagName: tag.toUpperCase(),
      nodeName: nodeType === 3 ? "#text" : nodeType === 8 ? "#comment" : tag.toUpperCase(),
      namespaceURI: "http://www.w3.org/1999/xhtml",
      ownerDocument: doc,
      parentNode: null,
      firstChild: null,
      lastChild: null,
      nextSibling: null,
      previousSibling: null,
      childNodes: [],
      nodeValue: text,
      textContent: "",
      value: "",
      set defaultValue(v: string) {
        node.value = String(v);
      },
      checked: false,
      disabled: false,
      style: {},
      attributes: {},
      listeners: new Map(),
      addEventListener(type, fn) {
        const set = this.listeners.get(type) ?? new Set();
        set.add(fn);
        this.listeners.set(type, set);
      },
      removeEventListener(type, fn) {
        this.listeners.get(type)?.delete(fn);
      },
      dispatchEvent(evt) {
        const eventObj = {
          ...evt,
          target: evt.target ?? this,
          currentTarget: this,
          bubbles: evt.bubbles ?? true,
          defaultPrevented: false,
          preventDefault() {
            this.defaultPrevented = true;
          },
          stopPropagation() {
            this.bubbles = false;
          }
        };
        let cur: StubNode | null = node;
        while (cur) {
          eventObj.currentTarget = cur;
          const handlers = cur.listeners.get(evt.type);
          if (handlers) {
            for (const fn of handlers) {
              fn(eventObj);
            }
          }
          cur = eventObj.bubbles ? cur.parentNode : null;
        }
        return !eventObj.defaultPrevented;
      },
      appendChild(child) {
        this.childNodes.push(child);
        linkChildren(this);
        return child;
      },
      insertBefore(child, ref) {
        const idx = ref ? this.childNodes.indexOf(ref) : -1;
        if (idx >= 0) {
          this.childNodes.splice(idx, 0, child);
        } else {
          this.childNodes.push(child);
        }
        linkChildren(this);
        return child;
      },
      removeChild(child) {
        const idx = this.childNodes.indexOf(child);
        if (idx >= 0) {
          this.childNodes.splice(idx, 1);
          child.parentNode = null;
          linkChildren(this);
        }
        return child;
      },
      setAttribute(name, val) {
        this.attributes[name] = String(val);
        if (name === "id") {
          this.id = String(val);
        }
      },
      removeAttribute(name) {
        delete this.attributes[name];
      },
      getAttribute(name) {
        return this.attributes[name] ?? null;
      },
      focus() {
        doc.activeElement = this;
      },
      blur() {
        if (doc.activeElement === this) {
          doc.activeElement = null;
        }
      },
      click() {
        this.dispatchEvent({ type: "click", bubbles: true });
      },
      querySelectorAll() {
        return [];
      },
      contains(other) {
        if (!other) {
          return false;
        }
        return findNode(node, (n) => n === other) !== null;
      },
      closest() {
        return null;
      }
    };
    return node;
  }

  const doc: StubDoc = {
    nodeType: 9,
    documentElement: { lang: "en" },
    body: null as unknown as StubNode,
    activeElement: null,
    listeners: docListeners,
    addEventListener(type, fn) {
      const set = docListeners.get(type) ?? new Set();
      set.add(fn);
      docListeners.set(type, set);
    },
    removeEventListener(type, fn) {
      docListeners.get(type)?.delete(fn);
    },
    createElement(tag) {
      return makeNode(1, tag);
    },
    createElementNS(ns, tag) {
      const n = makeNode(1, tag);
      n.namespaceURI = ns;
      return n;
    },
    createTextNode(text) {
      return makeNode(3, "#text", text);
    },
    createComment(text) {
      return makeNode(8, "#comment", text);
    },
    querySelectorAll() {
      return [];
    }
  };
  doc.body = makeNode(1, "body");
  return doc;
}

function findNode(root: StubNode, pred: (n: StubNode) => boolean): StubNode | null {
  if (pred(root)) {
    return root;
  }
  for (const child of root.childNodes) {
    const found = findNode(child, pred);
    if (found) {
      return found;
    }
  }
  return null;
}

function collectText(node: StubNode): string {
  if (node.nodeType === 3) {
    return node.nodeValue ?? "";
  }
  if (node.childNodes.length === 0 && node.textContent) {
    return node.textContent;
  }
  return node.childNodes.map(collectText).join("");
}

function invokeReactProp(node: StubNode, propName: string, arg?: unknown): void {
  const reactPropsKey = Object.keys(node).find((k) => k.startsWith("__reactProps$"));
  if (!reactPropsKey) {
    throw new Error(`Missing __reactProps$ on node ${node.id || node.tagName}`);
  }
  const propsObj = (node as unknown as Record<string, Record<string, unknown>>)[reactPropsKey];
  const fn = propsObj?.[propName];
  if (typeof fn !== "function") {
    throw new Error(`Missing ${propName} handler on node ${node.id || node.tagName}`);
  }
  (fn as (v: unknown) => void)(arg);
}

describe("nodeCoreHelpers", () => {
  it("validates and formats JSON objects strictly", () => {
    expect(parseCoreConfigJsonText("").ok).toBe(false);
    expect(parseCoreConfigJsonText("[]").ok).toBe(false);
    expect(parseCoreConfigJsonText("{bad").ok).toBe(false);

    const valid = parseCoreConfigJsonText(
      '{"client_fingerprint":"firefox","direct_port":8443}'
    );
    expect(valid.ok).toBe(true);
    expect(valid.value?.client_fingerprint).toBe("firefox");

    const formatted = formatJsonText('{"a":1,"b":{"c":true}}');
    expect(formatted.ok).toBe(true);
    expect(formatted.formatted).toContain('\n  "a": 1,');
    expect(formatJsonText("{broken").ok).toBe(false);
  });

  it("resolves core display names, JSON mode flags, and defaults", () => {
    expect(resolveCoreDisplayName("xray", [XRAY_SPEC, HAPROXY_SPEC])).toBe("Xray (VLESS)");
    expect(resolveCoreDisplayName("haproxy", [XRAY_SPEC, HAPROXY_SPEC])).toBe("HAProxy (L4)");
    expect(resolveCoreDisplayName("custom-core", [])).toBe("custom-core");

    expect(isJsonEditorMode("xray", "managed", [XRAY_SPEC])).toBe(true);
    expect(isJsonEditorMode("xray", "raw", [XRAY_SPEC])).toBe(true);
    expect(isJsonEditorMode("haproxy", "template", [HAPROXY_SPEC])).toBe(true);
    expect(isJsonEditorMode("haproxy", "raw", [HAPROXY_SPEC])).toBe(false);

    const xrayDefaults = resolveXrayFormValues({ ...XRAY_NODE, core_config: {} }, {});
    expect(xrayDefaults.client_fingerprint).toBe("firefox");
    expect(xrayDefaults.direct_port).toBe(8443);

    const haDefaults = resolveHAProxyFormValues({});
    expect(haDefaults.bind_ipv4).toBe(true);
    expect(haDefaults.bind_ipv6).toBe(true);
    expect(haDefaults.default_listen_port).toBe(443);
    expect(haDefaults.sni_routing_mode).toBe("auto");
    expect(haDefaults.maxconn).toBe(4096);
    expect(haDefaults.timeout_tunnel_sec).toBe(3600);
  });

  it("computes active HAProxy routes and line-by-line diffs accurately", () => {
    const routes = computeActiveHAProxyRoutes({
      nodeId: 2,
      chains: SAMPLE_CHAINS,
      defaultListenPort: 443,
      renderedConfig: SAMPLE_HAPROXY_RENDERED,
      nodes: [XRAY_NODE, HAPROXY_NODE]
    });
    expect(routes).toHaveLength(1);
    expect(routes[0]).toMatchObject({
      chainId: 11,
      entryPort: 443,
      downstreamSni: "exit.example.com",
      targetNodeName: "exit-eu-1",
      transitFamily: "ipv6"
    });

    const identical = computeLineDiff("line1\nline2\n", "line1\nline2\n");
    expect(identical.identical).toBe(true);
    expect(identical.addedCount).toBe(0);
    expect(identical.removedCount).toBe(0);

    const changed = computeLineDiff("alpha\nbeta\ngamma\n", "alpha\nbeta-2\ngamma\ndelta\n");
    expect(changed.identical).toBe(false);
    expect(changed.removedCount).toBe(1);
    expect(changed.addedCount).toBe(2);
    const splitRows = buildSplitDiffRows(changed.lines);
    expect(splitRows.some((r) => r.left?.kind === "remove" && r.right?.kind === "add")).toBe(
      true
    );
  });
});

describe("NodeCoreForm, NodeCoreJsonEditor, NodeCoreDiffView & NodeCoreConfigTab SSR", () => {
  const stubApi = new WaygateApiClient({
    fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
  });

  it("renders Xray form with Chrome X25519MLKEM768 DPI warning and Russian sub-tab labels", () => {
    const firefoxHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodeCoreConfigTab
            node={XRAY_NODE}
            cores={[XRAY_SPEC, HAPROXY_SPEC]}
            api={stubApi}
            initialSnapshot={SAMPLE_XRAY_SNAPSHOT}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(firefoxHtml).toContain("Xray (VLESS)");
    expect(firefoxHtml).toContain("Out of sync");
    expect(firefoxHtml).toContain("aaaa1111bbbb…");
    expect(firefoxHtml).toContain("eeee5555ffff…");
    expect(firefoxHtml).toContain('role="tablist"');
    expect(firefoxHtml).toContain("Configuration Form");
    expect(firefoxHtml).toContain("Config &amp; Template (JSON / Config)");
    expect(firefoxHtml).toContain("Generate X25519 Keypair");
    expect(firefoxHtml).not.toContain('id="wg-core-chrome-warning"');

    const chromeHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ToastProvider>
          <NodeCoreConfigTab
            node={XRAY_NODE}
            cores={[XRAY_SPEC, HAPROXY_SPEC]}
            api={stubApi}
            initialSnapshot={{
              ...SAMPLE_XRAY_SNAPSHOT,
              core_config: { ...XRAY_NODE.core_config, client_fingerprint: "chrome" }
            }}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(chromeHtml).toContain("Форма настройки");
    expect(chromeHtml).toContain("Конфиг и шаблон (JSON / Config)");
    expect(chromeHtml).toContain('id="wg-core-chrome-warning"');
    expect(chromeHtml).toContain("X25519MLKEM768");
  });

  it("renders HAProxy form with Frontends, Routing, Limits/Timeouts, and Active Chain Routes table", () => {
    const html = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodeCoreConfigTab
            node={HAPROXY_NODE}
            cores={[XRAY_SPEC, HAPROXY_SPEC]}
            chains={SAMPLE_CHAINS}
            api={stubApi}
            initialSnapshot={SAMPLE_HAPROXY_SNAPSHOT}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(html).toContain("HAProxy (L4)");
    expect(html).toContain("In sync");
    expect(html).toContain("Bind IPv4");
    expect(html).toContain("Bind IPv6");
    expect(html).toContain("Default Listen Port");
    expect(html).toContain("SNI Routing Mode");
    expect(html).toContain("Send PROXY protocol v2");
    expect(html).toContain("Max Connections (maxconn)");
    expect(html).toContain('data-testid="wg-core-haproxy-routes"');
    expect(html).toContain("Edge HA -&gt; Exit EU");
    expect(html).toContain(":443");
    expect(html).toContain("exit.example.com");
    expect(html).toContain("exit-eu-1");
    expect(html).toContain("ipv6");
    expect(html).not.toContain("Disabled");
  });

  it("renders JSON editor preview modes (rendered, deployed, diff) and masked secrets badge", () => {
    const renderedHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeCoreJsonEditor
          coreType="xray"
          configMode="managed"
          cores={[XRAY_SPEC]}
          coreConfigText="{}"
          configTemplateText=""
          jsonError={null}
          renderedConfig={SAMPLE_XRAY_RENDERED_MASKED}
          renderedHash="aaaa1111bbbb2222"
          deployedConfig={SAMPLE_XRAY_DEPLOYED_MASKED}
          deployedHash="cccc3333dddd4444"
          previewMode="rendered"
          onPreviewModeChange={() => undefined}
          onEditorTextChange={() => undefined}
          onFormatJson={() => undefined}
          onLoadFromRendered={() => undefined}
          onRefreshPreview={() => undefined}
          previewLoading={false}
          secretsMasked
          revealBusy={false}
          onToggleRevealSecrets={() => undefined}
        />
      </I18nProvider>
    );
    expect(renderedHtml).toContain("Secrets masked");
    expect(renderedHtml).toContain("Reveal secrets");
    expect(renderedHtml).toContain("[REDACTED]");
    expect(renderedHtml).toContain("config.json");

    const deployedHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeCoreJsonEditor
          coreType="xray"
          configMode="managed"
          cores={[XRAY_SPEC]}
          coreConfigText="{}"
          configTemplateText=""
          jsonError={null}
          renderedConfig={SAMPLE_XRAY_RENDERED_MASKED}
          renderedHash="aaaa1111bbbb2222"
          deployedConfig={SAMPLE_XRAY_DEPLOYED_MASKED}
          deployedHash="cccc3333dddd4444"
          deployedFetchError="agent timeout"
          previewMode="deployed"
          onPreviewModeChange={() => undefined}
          onEditorTextChange={() => undefined}
          onFormatJson={() => undefined}
          onLoadFromRendered={() => undefined}
          onRefreshPreview={() => undefined}
          previewLoading={false}
          secretsMasked
          revealBusy={false}
          onToggleRevealSecrets={() => undefined}
        />
      </I18nProvider>
    );
    expect(deployedHtml).toContain("agent timeout");
    expect(deployedHtml).toContain("cccc3333dddd");

    const diffHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <NodeCoreDiffView
          oldText={'{\n  "loglevel": "info"\n}'}
          newText={'{\n  "loglevel": "warning"\n}'}
        />
      </I18nProvider>
    );
    expect(diffHtml).toContain("+1 added");
    expect(diffHtml).toContain("-1 removed");
    expect(diffHtml).toContain('data-diff-kind="remove"');
    expect(diffHtml).toContain('data-diff-kind="add"');
  });

  it("renders dynamic core fields fallback for custom core types", () => {
    const customSpec: CoreSpecDTO = {
      type: "singbox",
      display_name: "sing-box",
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
      fields: [{ name: "mtu", label: "Tunnel MTU", type: "integer", default: 1400 }]
    };
    const html = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NodeCoreForm
            node={{ ...XRAY_NODE, core_type: "singbox" }}
            coreType="singbox"
            coreConfig={{ mtu: 1420 }}
            coreSpec={customSpec}
            api={stubApi}
            onChangeConfig={() => undefined}
          />
        </ToastProvider>
      </I18nProvider>
    );
    expect(html).toContain("Tunnel MTU");
    expect(html).toContain('value="1420"');
  });
});

describe("NodeCoreConfigTab interactive workflows", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  function setupStubDom() {
    const doc = createStubDocument();
    vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
    vi.stubGlobal("window", {
      HTMLIFrameElement: class {},
      localStorage: { getItem: () => null, setItem: () => undefined },
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      setTimeout: globalThis.setTimeout.bind(globalThis),
      clearTimeout: globalThis.clearTimeout.bind(globalThis)
    });
    vi.stubGlobal("document", doc);
    const container = doc.createElement("div");
    doc.body.appendChild(container);
    return { doc, container: container as unknown as HTMLElement, rootStub: container };
  }

  it("supports live JSON validation, Format JSON, bidirectional sync without overwrite, reveal_secrets, Dry-run Validate, Save & Apply, and Reset", async () => {
    const resolveUrl = (input: RequestInfo | URL): string =>
      typeof input === "string" ? input : input instanceof URL ? input.href : input.url;

    const previewCalls: Array<Record<string, unknown>> = [];
    const validateCalls: Array<Record<string, unknown>> = [];
    const updateCalls: Array<Record<string, unknown>> = [];
    const resetCalls: Array<Record<string, unknown>> = [];
    const getConfigUrls: string[] = [];

    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = resolveUrl(input);
      const method = (init?.method ?? "GET").toUpperCase();
      const rawBody = typeof init?.body === "string" ? init.body : "";
      const body = rawBody ? (JSON.parse(rawBody) as Record<string, unknown>) : {};

      if (url.endsWith("/api/v1/cores")) {
        return Promise.resolve(
          new Response(JSON.stringify({ items: [XRAY_SPEC, HAPROXY_SPEC] }), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/nodes/1/config/preview")) {
        previewCalls.push(body);
        const reveal = Boolean(body.reveal_secrets);
        const resp: NodeConfigPreviewDTO = {
          node_id: 1,
          core_type: "xray",
          config_mode: (body.config_mode as "managed" | "template" | "raw") ?? "managed",
          core_config: (body.core_config as Record<string, unknown>) ?? {},
          rendered_config: reveal
            ? SAMPLE_XRAY_RENDERED_REVEALED
            : SAMPLE_XRAY_RENDERED_MASKED,
          rendered_hash: "9999888877776666",
          structural_hash: "1111222233334444",
          config_format: "json",
          secrets_masked: !reveal
        };
        return Promise.resolve(
          new Response(JSON.stringify(resp), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/nodes/1/config/validate")) {
        validateCalls.push(body);
        const resp: NodeConfigValidationDTO = {
          valid: true,
          core_type: "xray",
          config_mode: "managed",
          rendered_hash: "9999888877776666",
          agent_checked: true,
          agent_valid: true,
          warnings: ["Check cover TLS port 9443 reachability"]
        };
        return Promise.resolve(
          new Response(JSON.stringify(resp), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/nodes/1/config/reset")) {
        resetCalls.push(body);
        const resp: NodeConfigUpdateResponse = {
          core_type: "xray",
          config_mode: "managed",
          core_config: XRAY_NODE.core_config ?? {},
          rendered_hash: "reset1234567890",
          applied: true,
          applied_hash: "reset1234567890",
          node: XRAY_NODE
        };
        return Promise.resolve(
          new Response(JSON.stringify(resp), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.endsWith("/api/v1/nodes/reality-keygen")) {
        const kp: RealityKeypairDTO = {
          private_key: "fixture-priv-key",
          public_key: "fixture-pub-key",
          short_id: "deadbeef"
        };
        return Promise.resolve(
          new Response(JSON.stringify(kp), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/nodes/1/config") && method === "GET") {
        getConfigUrls.push(url);
        const reveal = url.includes("reveal_secrets=true");
        const snap: NodeConfigSnapshotDTO = {
          ...SAMPLE_XRAY_SNAPSHOT,
          rendered_config: reveal
            ? SAMPLE_XRAY_RENDERED_REVEALED
            : SAMPLE_XRAY_RENDERED_MASKED,
          secrets_masked: !reveal
        };
        return Promise.resolve(
          new Response(JSON.stringify(snap), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/nodes/1/config") && method === "PUT") {
        updateCalls.push(body);
        const resp: NodeConfigUpdateResponse = {
          core_type: "xray",
          config_mode: (body.config_mode as "managed" | "template" | "raw") ?? "managed",
          core_config: (body.core_config as Record<string, unknown>) ?? {},
          rendered_hash: "applied123456789",
          applied: true,
          applied_hash: "applied123456789",
          node: XRAY_NODE
        };
        return Promise.resolve(
          new Response(JSON.stringify(resp), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      return Promise.resolve(new Response("{}", { status: 404 }));
    });

    const api = new WaygateApiClient({ fetchImpl: fetchMock });
    const onApplied = vi.fn();
    const { doc, container, rootStub } = setupStubDom();
    const root = createRoot(container);

    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastProvider>
            <NodeCoreConfigTab node={XRAY_NODE} api={api} onApplied={onApplied} />
          </ToastProvider>
        </I18nProvider>
      );
      await Promise.resolve();
      await Promise.resolve();
    });

    // Initial mount fetches listCores() and getNodeConfig(1)
    expect(getConfigUrls).toHaveLength(1);
    expect(getConfigUrls[0]).not.toContain("reveal_secrets=true");

    // 1. Keypair generation adds short_id and renders keygen result
    const keygenBtn = findNode(rootStub, (n) => n.id === "wg-core-keygen-btn");
    expect(keygenBtn).not.toBeNull();
    await act(async () => {
      invokeReactProp(keygenBtn!, "onClick", {});
      await Promise.resolve();
    });
    const keygenBox = findNode(
      rootStub,
      (n) => n.attributes["data-testid"] === "wg-core-keygen-result"
    );
    expect(keygenBox).not.toBeNull();
    expect(collectText(keygenBox!)).toContain("fixture-pub-key");
    expect(collectText(keygenBox!)).toContain("deadbeef");

    // 2. Switch to Config/JSON editor sub-tab, verify bidirectional sync kept deadbeef
    const editorSubTab = findNode(rootStub, (n) => n.id === "wg-core-subtab-editor");
    act(() => {
      invokeReactProp(editorSubTab!, "onClick", {});
    });
    const textarea = findNode(rootStub, (n) => n.id === "wg-core-json-textarea");
    expect(textarea?.value).toContain("deadbeef");

    // 3. Invalid JSON sets jsonError without overwriting Form state when switching back
    act(() => {
      invokeReactProp(textarea!, "onChange", { target: { value: "{broken json" } });
    });
    const statusPill = findNode(
      rootStub,
      (n) => n.attributes["data-testid"] === "wg-core-json-status"
    );
    expect(collectText(statusPill!)).toContain("Invalid JSON");

    // Switch to Form tab and back to Editor tab — user's invalid draft must NOT be overwritten!
    const formSubTab = findNode(rootStub, (n) => n.id === "wg-core-subtab-form");
    act(() => {
      invokeReactProp(formSubTab!, "onClick", {});
    });
    expect(collectText(rootStub)).toContain("syntax errors");
    act(() => {
      invokeReactProp(editorSubTab!, "onClick", {});
    });
    const textareaAfterSwitch = findNode(rootStub, (n) => n.id === "wg-core-json-textarea");
    expect(textareaAfterSwitch?.value).toBe("{broken json");

    // 4. Compact valid JSON + Format JSON button formats cleanly and updates Form
    act(() => {
      invokeReactProp(textareaAfterSwitch!, "onChange", {
        target: { value: '{"client_fingerprint":"chrome","direct_port":8443}' }
      });
    });
    const formatBtn = findNode(rootStub, (n) => n.id === "wg-core-format-json");
    act(() => {
      invokeReactProp(formatBtn!, "onClick", {});
    });
    const formattedTextarea = findNode(rootStub, (n) => n.id === "wg-core-json-textarea");
    expect(formattedTextarea?.value).toContain('\n  "client_fingerprint": "chrome"');

    // Verify Form tab shows Chrome warning from JSON edit!
    act(() => {
      invokeReactProp(formSubTab!, "onClick", {});
    });
    expect(findNode(rootStub, (n) => n.id === "wg-core-chrome-warning")).not.toBeNull();

    // 5. Switch back to editor and test Reveal secrets (calls getNodeConfig + previewNodeConfig with reveal_secrets=true)
    act(() => {
      invokeReactProp(editorSubTab!, "onClick", {});
    });
    const revealBtn = findNode(rootStub, (n) => n.id === "wg-core-reveal-secrets");
    await act(async () => {
      invokeReactProp(revealBtn!, "onClick", {});
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(getConfigUrls.some((u) => u.includes("reveal_secrets=true"))).toBe(true);
    expect(previewCalls.some((c) => c.reveal_secrets === true)).toBe(true);

    // Switch to rendered preview mode and check revealed secret appears
    const renderedBtn = findNode(rootStub, (n) => n.id === "wg-core-preview-rendered");
    act(() => {
      invokeReactProp(renderedBtn!, "onClick", {});
    });
    expect(collectText(rootStub)).toContain("fixture-revealed-private-key-test");

    // 6. Diff button in status header switches to diff view
    const diffBtn = findNode(rootStub, (n) => n.id === "wg-core-diff-btn");
    act(() => {
      invokeReactProp(diffBtn!, "onClick", {});
    });
    expect(
      findNode(rootStub, (n) => n.attributes["data-diff-layout"] === "unified")
    ).not.toBeNull();

    // 7. Dry-run Validate button sends dry_run_agent: true and displays validation banner
    const validateBtn = findNode(rootStub, (n) => n.id === "wg-core-validate-btn");
    await act(async () => {
      invokeReactProp(validateBtn!, "onClick", {});
      await Promise.resolve();
    });
    expect(validateCalls).toHaveLength(1);
    expect(validateCalls[0].dry_run_agent).toBe(true);
    const valBanner = findNode(rootStub, (n) => n.id === "wg-core-validation-banner");
    expect(valBanner).not.toBeNull();
    expect(collectText(valBanner!)).toContain("agent dry-run validation succeeded");
    expect(collectText(valBanner!)).toContain("Check cover TLS port 9443 reachability");

    // 8. Save & Apply calls updateNodeConfig(..., { apply: true }) and triggers onApplied
    const saveBtn = findNode(rootStub, (n) => n.id === "wg-core-save-apply-btn");
    await act(async () => {
      invokeReactProp(saveBtn!, "onClick", {});
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(updateCalls).toHaveLength(1);
    expect(updateCalls[0].apply).toBe(true);
    expect(onApplied).toHaveBeenCalledTimes(1);

    // 9. Reset to Auto-Generation opens ConfirmModal and calls resetNodeConfig(..., { apply: true })
    const resetBtn = findNode(rootStub, (n) => n.id === "wg-core-reset-btn");
    act(() => {
      invokeReactProp(resetBtn!, "onClick", {});
    });
    const confirmResetBtn = findNode(
      doc.body,
      (n) => n.tagName === "BUTTON" && collectText(n).includes("Reset & Apply")
    );
    expect(confirmResetBtn).not.toBeNull();
    await act(async () => {
      invokeReactProp(confirmResetBtn!, "onClick", {});
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(resetCalls).toHaveLength(1);
    expect(resetCalls[0].apply).toBe(true);
    expect(onApplied).toHaveBeenCalledTimes(2);

    act(() => {
      root.unmount();
    });
  });

  it("syncs Form edits to JSON draft with debounced preview, handles template/raw modes, and loads HAProxy active routes", async () => {
    vi.useFakeTimers();
    const resolveUrl = (input: RequestInfo | URL): string =>
      typeof input === "string" ? input : input instanceof URL ? input.href : input.url;

    const previewPayloads: Array<Record<string, unknown>> = [];
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = resolveUrl(input);
      const rawBody = typeof init?.body === "string" ? init.body : "";
      const body = rawBody ? (JSON.parse(rawBody) as Record<string, unknown>) : {};

      if (url.endsWith("/api/v1/cores")) {
        return Promise.resolve(
          new Response(JSON.stringify({ items: [XRAY_SPEC, HAPROXY_SPEC] }), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.endsWith("/api/v1/chains")) {
        return Promise.resolve(
          new Response(JSON.stringify({ items: SAMPLE_CHAINS }), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.endsWith("/api/v1/nodes")) {
        return Promise.resolve(
          new Response(JSON.stringify({ items: [XRAY_NODE, HAPROXY_NODE] }), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/nodes/2/config/preview")) {
        previewPayloads.push(body);
        const resp: NodeConfigPreviewDTO = {
          node_id: 2,
          core_type: "haproxy",
          config_mode: (body.config_mode as "managed" | "template" | "raw") ?? "managed",
          core_config: (body.core_config as Record<string, unknown>) ?? {},
          rendered_config: SAMPLE_HAPROXY_RENDERED,
          rendered_hash: "ha-preview-hash",
          structural_hash: "ha-struct-hash",
          config_format: "haproxy",
          secrets_masked: true
        };
        return Promise.resolve(
          new Response(JSON.stringify(resp), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      if (url.includes("/api/v1/nodes/2/config")) {
        return Promise.resolve(
          new Response(JSON.stringify(SAMPLE_HAPROXY_SNAPSHOT), {
            status: 200,
            headers: { "Content-Type": "application/json" }
          })
        );
      }
      return Promise.resolve(new Response("{}", { status: 404 }));
    });

    const api = new WaygateApiClient({ fetchImpl: fetchMock });
    const { container, rootStub } = setupStubDom();
    const root = createRoot(container);

    await act(async () => {
      root.render(
        <I18nProvider initialLang="en">
          <ToastProvider>
            <NodeCoreConfigTab node={HAPROXY_NODE} api={api} />
          </ToastProvider>
        </I18nProvider>
      );
      await Promise.resolve();
      await Promise.resolve();
    });

    // HAProxy active routes table populated via listChains + listNodes
    const routesTable = findNode(
      rootStub,
      (n) => n.attributes["data-testid"] === "wg-core-haproxy-routes"
    );
    expect(routesTable).not.toBeNull();
    expect(collectText(routesTable!)).toContain("exit.example.com");

    // Edit maxconn in Form -> triggers debounced previewNodeConfig and updates JSON draft
    const maxconnInput = findNode(rootStub, (n) => n.id === "wg-core-ha-maxconn");
    act(() => {
      invokeReactProp(maxconnInput!, "onChange", { target: { value: "8192" } });
    });
    await act(async () => {
      vi.advanceTimersByTime(320);
      await Promise.resolve();
    });
    expect(previewPayloads).toHaveLength(1);
    expect((previewPayloads[0].core_config as Record<string, unknown>).maxconn).toBe(8192);

    const editorSubTab = findNode(rootStub, (n) => n.id === "wg-core-subtab-editor");
    act(() => {
      invokeReactProp(editorSubTab!, "onClick", {});
    });
    const managedTextarea = findNode(rootStub, (n) => n.id === "wg-core-json-textarea");
    expect(managedTextarea?.value).toContain("8192");

    // Switch to raw mode for HAProxy -> non-JSON haproxy.cfg allowed cleanly without JSON error
    const rawModeBtn = findNode(rootStub, (n) => n.id === "wg-core-mode-raw");
    act(() => {
      invokeReactProp(rawModeBtn!, "onClick", {});
    });
    const loadRenderedBtn = findNode(rootStub, (n) => n.id === "wg-core-load-rendered");
    expect(loadRenderedBtn).not.toBeNull();
    await act(async () => {
      invokeReactProp(loadRenderedBtn!, "onClick", {});
      await Promise.resolve();
    });
    const rawTextarea = findNode(rootStub, (n) => n.id === "wg-core-json-textarea");
    expect(rawTextarea?.value).toContain("frontend ft_port_443");
    expect(
      findNode(rootStub, (n) => n.attributes["data-testid"] === "wg-core-json-status")
    ).toBeNull();

    act(() => {
      root.unmount();
    });
  });
});
