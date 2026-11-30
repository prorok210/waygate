import { useMemo, useState } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  CoreFieldMetadataDTO,
  CoreSpecDTO,
  NodeDTO,
  RealityKeypairDTO
} from "../api/types";
import { AlertIcon, KeyIcon } from "../components/Icons";
import { Select } from "../components/Select";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import {
  cloneConfigObject,
  computeActiveHAProxyRoutes,
  parseOptionalInt,
  parseShortIdsInput,
  resolveHAProxyFormValues,
  resolveXrayFormValues,
  setNestedConfigField,
  type HAProxyResolvedConfig,
  type XrayResolvedConfig
} from "./nodeCoreHelpers";
import { getNodeCoreMessages, type NodeCoreMessages } from "./nodeCoreI18n";

export interface NodeCoreFormProps {
  node: NodeDTO;
  coreType: string;
  coreConfig: Record<string, unknown>;
  coreSpec?: CoreSpecDTO;
  chains?: ChainDTO[];
  nodes?: NodeDTO[];
  renderedConfig?: string;
  api: WaygateApiClient;
  hasJsonError?: boolean;
  onChangeConfig: (next: Record<string, unknown>) => void;
  onNodeKeysUpdated?: (updatedNode: NodeDTO) => void;
}

function updateTopField(
  config: Record<string, unknown>,
  key: string,
  value: unknown,
  onChangeConfig: (next: Record<string, unknown>) => void
) {
  const next = cloneConfigObject(config);
  if (value === undefined || value === "") {
    delete next[key];
  } else {
    next[key] = value;
  }
  onChangeConfig(next);
}

function XrayExtraTransportFields({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  if (values.client_transport === "ws") {
    return (
      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-ws-path">{msg.xray.wsPath}</label>
          <input
            id="wg-core-ws-path"
            className="wg-input wg-mono"
            value={values.ws_path}
            onChange={(e) =>
              updateTopField(coreConfig, "ws_path", e.target.value, onChangeConfig)
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-ws-host">{msg.xray.wsHost}</label>
          <input
            id="wg-core-ws-host"
            className="wg-input wg-mono"
            value={values.ws_host}
            onChange={(e) =>
              updateTopField(coreConfig, "ws_host", e.target.value, onChangeConfig)
            }
          />
        </div>
      </div>
    );
  }
  if (values.client_transport === "grpc") {
    return (
      <div className="wg-field">
        <label htmlFor="wg-core-grpc-service">{msg.xray.grpcServiceName}</label>
        <input
          id="wg-core-grpc-service"
          className="wg-input wg-mono"
          value={values.grpc_service_name}
          onChange={(e) =>
            updateTopField(coreConfig, "grpc_service_name", e.target.value, onChangeConfig)
          }
        />
      </div>
    );
  }
  if (values.client_transport === "httpupgrade") {
    return (
      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-hu-path">{msg.xray.httpupgradePath}</label>
          <input
            id="wg-core-hu-path"
            className="wg-input wg-mono"
            value={values.httpupgrade_path}
            onChange={(e) =>
              updateTopField(coreConfig, "httpupgrade_path", e.target.value, onChangeConfig)
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-hu-host">{msg.xray.httpupgradeHost}</label>
          <input
            id="wg-core-hu-host"
            className="wg-input wg-mono"
            value={values.httpupgrade_host}
            onChange={(e) =>
              updateTopField(coreConfig, "httpupgrade_host", e.target.value, onChangeConfig)
            }
          />
        </div>
      </div>
    );
  }
  return null;
}

function XrayXhttpTuningFields({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  return (
    <>
      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-spider-x">{msg.xray.spiderX}</label>
          <input
            id="wg-core-spider-x"
            className="wg-input wg-mono"
            value={values.spider_x}
            onChange={(e) =>
              updateTopField(coreConfig, "spider_x", e.target.value, onChangeConfig)
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-xhttp-path">{msg.xray.xhttpPath}</label>
          <input
            id="wg-core-xhttp-path"
            className="wg-input wg-mono"
            value={values.xhttp_path}
            onChange={(e) =>
              updateTopField(coreConfig, "xhttp_path", e.target.value, onChangeConfig)
            }
          />
        </div>
      </div>

      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-xhttp-mode">{msg.xray.xhttpMode}</label>
          <Select
            id="wg-core-xhttp-mode"
            value={values.xhttp_mode}
            options={[
              { value: "auto", label: "auto" },
              { value: "packet-up", label: "packet-up" },
              { value: "stream-up", label: "stream-up" },
              { value: "stream-one", label: "stream-one" }
            ]}
            onChange={(val) => updateTopField(coreConfig, "xhttp_mode", val, onChangeConfig)}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-x-padding">{msg.xray.xPaddingBytes}</label>
          <input
            id="wg-core-x-padding"
            className="wg-input wg-mono"
            value={values.x_padding_bytes}
            onChange={(e) =>
              updateTopField(coreConfig, "x_padding_bytes", e.target.value, onChangeConfig)
            }
          />
        </div>
      </div>
    </>
  );
}

function XrayTransportSection({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.xray.transportSection}</h4>
          <span className="wg-core-section-sub">{msg.xray.transportSectionSub}</span>
        </div>
      </div>

      <div className="wg-core-grid-3">
        <div className="wg-field">
          <label htmlFor="wg-core-client-transport">{msg.xray.clientTransport}</label>
          <Select
            id="wg-core-client-transport"
            value={values.client_transport}
            options={[
              { value: "xhttp", label: "XHTTP" },
              { value: "vision", label: "VLESS Vision (TCP)" },
              { value: "ws", label: "WebSocket" },
              { value: "grpc", label: "gRPC" },
              { value: "httpupgrade", label: "HTTPUpgrade" }
            ]}
            onChange={(val) =>
              updateTopField(coreConfig, "client_transport", val, onChangeConfig)
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-transit-transport">{msg.xray.transitTransport}</label>
          <Select
            id="wg-core-transit-transport"
            value={values.transit_transport}
            options={[
              { value: "xhttp", label: "XHTTP" },
              { value: "vision", label: "VLESS Vision" }
            ]}
            onChange={(val) =>
              updateTopField(coreConfig, "transit_transport", val, onChangeConfig)
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-fingerprint">{msg.xray.clientFingerprint}</label>
          <Select
            id="wg-core-fingerprint"
            value={values.client_fingerprint}
            options={[
              { value: "firefox", label: "Firefox (default)" },
              { value: "chrome", label: "Chrome" },
              { value: "safari", label: "Safari" },
              { value: "ios", label: "iOS" },
              { value: "android", label: "Android" },
              { value: "edge", label: "Edge" },
              { value: "random", label: "Random" },
              { value: "randomized", label: "Randomized" }
            ]}
            onChange={(val) =>
              updateTopField(coreConfig, "client_fingerprint", val, onChangeConfig)
            }
          />
        </div>
      </div>

      {values.client_fingerprint === "chrome" ? (
        <div id="wg-core-chrome-warning" className="wg-banner wg-banner-warn" role="alert">
          <div className="wg-banner-content">
            <AlertIcon size={16} />
            <div>
              <strong>{msg.xray.chromeWarningTitle}:</strong> {msg.xray.chromeWarningBody}
            </div>
          </div>
        </div>
      ) : null}

      <XrayXhttpTuningFields
        values={values}
        coreConfig={coreConfig}
        msg={msg}
        onChangeConfig={onChangeConfig}
      />

      <XrayExtraTransportFields
        values={values}
        coreConfig={coreConfig}
        msg={msg}
        onChangeConfig={onChangeConfig}
      />
    </section>
  );
}

function XrayKeygenResultCard({
  keypair,
  applyBusy,
  msg,
  onApply
}: {
  keypair: RealityKeypairDTO;
  applyBusy: boolean;
  msg: NodeCoreMessages;
  onApply: () => void;
}) {
  return (
    <div className="wg-core-keygen-box" data-testid="wg-core-keygen-result">
      <div className="wg-core-keygen-head">
        <span className="wg-small">{msg.xray.generatedKeyHint}</span>
        <button
          id="wg-core-apply-keys-btn"
          type="button"
          className="wg-btn wg-btn-sm wg-btn-primary"
          disabled={applyBusy}
          onClick={onApply}
        >
          {applyBusy ? msg.xray.applyingKeys : msg.xray.applyKeysToNode}
        </button>
      </div>
      <div className="wg-core-keygen-values">
        <div className="wg-core-keygen-kv">
          <span>{msg.xray.generatedPublicKey}</span>
          <code>{keypair.public_key}</code>
        </div>
        <div className="wg-core-keygen-kv">
          <span>{msg.xray.generatedShortId}</span>
          <code>{keypair.short_id}</code>
        </div>
      </div>
    </div>
  );
}

function XrayRealityPortsRow({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  return (
    <div className="wg-core-grid-3">
      <div className="wg-field">
        <label htmlFor="wg-core-cover-port">{msg.xray.coverTlsPort}</label>
        <input
          id="wg-core-cover-port"
          className="wg-input wg-mono"
          type="number"
          min={1}
          max={65535}
          value={values.cover_tls_port}
          onChange={(e) =>
            updateTopField(
              coreConfig,
              "cover_tls_port",
              parseOptionalInt(e.target.value),
              onChangeConfig
            )
          }
        />
      </div>
      <div className="wg-field">
        <label htmlFor="wg-core-direct-port">{msg.xray.directPort}</label>
        <input
          id="wg-core-direct-port"
          className="wg-input wg-mono"
          type="number"
          min={1}
          max={65535}
          value={values.direct_port}
          onChange={(e) =>
            updateTopField(
              coreConfig,
              "direct_port",
              parseOptionalInt(e.target.value),
              onChangeConfig
            )
          }
        />
      </div>
      <div className="wg-field">
        <label htmlFor="wg-core-transit-port">{msg.xray.transitPort}</label>
        <input
          id="wg-core-transit-port"
          className="wg-input wg-mono"
          type="number"
          min={1}
          max={65535}
          value={values.transit_port}
          onChange={(e) =>
            updateTopField(
              coreConfig,
              "transit_port",
              parseOptionalInt(e.target.value),
              onChangeConfig
            )
          }
        />
      </div>
    </div>
  );
}

function XrayRealityTargetFields({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  const [shortIdsDraft, setShortIdsDraft] = useState<string | null>(null);
  const shortIdsDisplay = shortIdsDraft ?? values.short_ids.join(", ");

  return (
    <>
      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-reality-mode">{msg.xray.realityMode}</label>
          <Select
            id="wg-core-reality-mode"
            value={values.reality_mode}
            options={[
              { value: "self_steal", label: msg.xray.realitySelfSteal },
              { value: "external", label: msg.xray.realityExternal }
            ]}
            onChange={(val) => updateTopField(coreConfig, "reality_mode", val, onChangeConfig)}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-reality-sni">{msg.xray.realitySni}</label>
          <input
            id="wg-core-reality-sni"
            className="wg-input wg-mono"
            placeholder="edge.example.com"
            value={values.reality_sni}
            onChange={(e) =>
              updateTopField(coreConfig, "reality_sni", e.target.value, onChangeConfig)
            }
          />
        </div>
      </div>

      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-reality-dest">{msg.xray.realityDest}</label>
          <input
            id="wg-core-reality-dest"
            className="wg-input wg-mono"
            placeholder="example.com:443"
            value={values.reality_dest}
            onChange={(e) =>
              updateTopField(coreConfig, "reality_dest", e.target.value, onChangeConfig)
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-short-ids">{msg.xray.shortIds}</label>
          <input
            id="wg-core-short-ids"
            className="wg-input wg-mono"
            placeholder="01020304, a1b2c3d4"
            value={shortIdsDisplay}
            onChange={(e) => {
              setShortIdsDraft(e.target.value);
              const parsed = parseShortIdsInput(e.target.value);
              updateTopField(
                coreConfig,
                "short_ids",
                parsed.length > 0 ? parsed : undefined,
                onChangeConfig
              );
            }}
            onBlur={() => setShortIdsDraft(null)}
          />
          <span className="wg-field-hint">{msg.xray.shortIdsHint}</span>
        </div>
      </div>
    </>
  );
}

function XrayRealitySection({
  node,
  values,
  coreConfig,
  msg,
  api,
  onChangeConfig,
  onNodeKeysUpdated
}: {
  node: NodeDTO;
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  api: WaygateApiClient;
  onChangeConfig: (next: Record<string, unknown>) => void;
  onNodeKeysUpdated?: (updatedNode: NodeDTO) => void;
}) {
  const toast = useToast();
  const [keygenBusy, setKeygenBusy] = useState(false);
  const [applyKeysBusy, setApplyKeysBusy] = useState(false);
  const [generatedKeypair, setGeneratedKeypair] = useState<RealityKeypairDTO | null>(null);

  async function handleGenerateKeypair() {
    setKeygenBusy(true);
    try {
      const kp = await api.generateRealityKeypair();
      setGeneratedKeypair(kp);
      const nextIds = values.short_ids.includes(kp.short_id)
        ? values.short_ids
        : [...values.short_ids, kp.short_id];
      updateTopField(coreConfig, "short_ids", nextIds, onChangeConfig);
      toast.success(msg.xray.keygenSuccess);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : msg.xray.keygenError);
    } finally {
      setKeygenBusy(false);
    }
  }

  async function handleApplyKeysToNode() {
    if (!generatedKeypair) {
      return;
    }
    setApplyKeysBusy(true);
    try {
      const updated = await api.updateNode(node.id, {
        reality_private_key: generatedKeypair.private_key,
        reality_public_key: generatedKeypair.public_key,
        reality_short_id: generatedKeypair.short_id
      });
      onNodeKeysUpdated?.(updated);
      toast.success(msg.xray.applyKeysSuccess);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : msg.xray.applyKeysError);
    } finally {
      setApplyKeysBusy(false);
    }
  }

  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.xray.realitySection}</h4>
          <span className="wg-core-section-sub">{msg.xray.realitySectionSub}</span>
        </div>
        <button
          id="wg-core-keygen-btn"
          type="button"
          className="wg-btn wg-btn-info wg-btn-sm"
          disabled={keygenBusy}
          onClick={() => void handleGenerateKeypair()}
        >
          <KeyIcon size={14} />
          {keygenBusy ? msg.xray.generatingKeypair : msg.xray.generateKeypair}
        </button>
      </div>

      {generatedKeypair ? (
        <XrayKeygenResultCard
          keypair={generatedKeypair}
          applyBusy={applyKeysBusy}
          msg={msg}
          onApply={() => void handleApplyKeysToNode()}
        />
      ) : null}

      <XrayRealityTargetFields
        values={values}
        coreConfig={coreConfig}
        msg={msg}
        onChangeConfig={onChangeConfig}
      />

      <XrayRealityPortsRow
        values={values}
        coreConfig={coreConfig}
        msg={msg}
        onChangeConfig={onChangeConfig}
      />

      <label className="wg-checkbox">
        <input
          id="wg-core-exit-sni-mux"
          type="checkbox"
          checked={values.exit_sni_mux}
          onChange={(e) =>
            updateTopField(coreConfig, "exit_sni_mux", e.target.checked, onChangeConfig)
          }
        />
        {msg.xray.exitSniMux}
      </label>
    </section>
  );
}

function XrayKeepaliveSection({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.xray.keepaliveSection}</h4>
          <span className="wg-core-section-sub">{msg.xray.keepaliveSectionSub}</span>
        </div>
      </div>

      <div className="wg-core-grid-3">
        <div className="wg-field">
          <label htmlFor="wg-core-xmux-keepalive">{msg.xray.xmuxKeepAlivePeriod}</label>
          <input
            id="wg-core-xmux-keepalive"
            className="wg-input wg-mono"
            type="number"
            min={0}
            value={values.xmux_h_keep_alive_period}
            placeholder="30"
            onChange={(e) =>
              onChangeConfig(
                setNestedConfigField(
                  coreConfig,
                  "xmux",
                  "h_keep_alive_period",
                  parseOptionalInt(e.target.value)
                )
              )
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-xmux-concurrency">{msg.xray.xmuxMaxConcurrency}</label>
          <input
            id="wg-core-xmux-concurrency"
            className="wg-input wg-mono"
            value={values.xmux_max_concurrency}
            placeholder="16-32"
            onChange={(e) =>
              onChangeConfig(
                setNestedConfigField(coreConfig, "xmux", "max_concurrency", e.target.value)
              )
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-xmux-connections">{msg.xray.xmuxMaxConnections}</label>
          <input
            id="wg-core-xmux-connections"
            className="wg-input wg-mono"
            value={values.xmux_max_connections}
            placeholder="0"
            onChange={(e) =>
              onChangeConfig(
                setNestedConfigField(coreConfig, "xmux", "max_connections", e.target.value)
              )
            }
          />
        </div>
      </div>

      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-sockopt-keepalive">
            {msg.xray.sockoptKeepAliveInterval}
          </label>
          <input
            id="wg-core-sockopt-keepalive"
            className="wg-input wg-mono"
            type="number"
            min={0}
            value={values.sockopt_tcp_keep_alive_interval}
            placeholder="30"
            onChange={(e) =>
              onChangeConfig(
                setNestedConfigField(
                  coreConfig,
                  "sockopt",
                  "tcp_keep_alive_interval",
                  parseOptionalInt(e.target.value)
                )
              )
            }
          />
        </div>
        <div className="wg-field" style={{ justifyContent: "flex-end" }}>
          <div className="wg-core-checkbox-row">
            <label className="wg-checkbox">
              <input
                id="wg-core-sockopt-tfo"
                type="checkbox"
                checked={values.sockopt_tcp_fast_open}
                onChange={(e) =>
                  onChangeConfig(
                    setNestedConfigField(
                      coreConfig,
                      "sockopt",
                      "tcp_fast_open",
                      e.target.checked
                    )
                  )
                }
              />
              {msg.xray.sockoptTcpFastOpen}
            </label>
            <label className="wg-checkbox">
              <input
                id="wg-core-sockopt-proxy"
                type="checkbox"
                checked={values.sockopt_accept_proxy_protocol}
                onChange={(e) =>
                  onChangeConfig(
                    setNestedConfigField(
                      coreConfig,
                      "sockopt",
                      "accept_proxy_protocol",
                      e.target.checked
                    )
                  )
                }
              />
              {msg.xray.sockoptAcceptProxyProtocol}
            </label>
          </div>
        </div>
      </div>
    </section>
  );
}

function XrayRoutingSniffingSection({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  const destOverrides = ["http", "tls", "quic"];

  function toggleDestOverride(proto: string) {
    const exists = values.sniffing_dest_override.includes(proto);
    const nextList = exists
      ? values.sniffing_dest_override.filter((item) => item !== proto)
      : [...values.sniffing_dest_override, proto];
    onChangeConfig(setNestedConfigField(coreConfig, "sniffing", "dest_override", nextList));
  }

  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.xray.routingSection}</h4>
          <span className="wg-core-section-sub">{msg.xray.routingSectionSub}</span>
        </div>
      </div>

      <div className="wg-core-grid-3">
        <div className="wg-field">
          <label htmlFor="wg-core-domain-strategy">{msg.xray.domainStrategy}</label>
          <Select
            id="wg-core-domain-strategy"
            value={values.domain_strategy}
            options={[
              { value: "auto", label: "auto" },
              { value: "AsIs", label: "AsIs" },
              { value: "IPIfNonMatch", label: "IPIfNonMatch" },
              { value: "IPOnDemand", label: "IPOnDemand" }
            ]}
            onChange={(val) =>
              updateTopField(coreConfig, "domain_strategy", val, onChangeConfig)
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-sniffing-enabled">{msg.xray.sniffingEnabled}</label>
          <Select
            id="wg-core-sniffing-enabled"
            value={values.sniffing_enabled}
            options={[
              { value: "auto", label: msg.common.modeAutoLabel },
              { value: "true", label: msg.common.modeTrueLabel },
              { value: "false", label: msg.common.modeFalseLabel }
            ]}
            onChange={(val) =>
              onChangeConfig(setNestedConfigField(coreConfig, "sniffing", "enabled", val))
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-block-private">{msg.xray.blockPrivateIps}</label>
          <Select
            id="wg-core-block-private"
            value={values.block_private_ips}
            options={[
              { value: "auto", label: msg.common.modeAutoLabel },
              { value: "true", label: msg.common.modeTrueLabel },
              { value: "false", label: msg.common.modeFalseLabel }
            ]}
            onChange={(val) =>
              updateTopField(coreConfig, "block_private_ips", val, onChangeConfig)
            }
          />
        </div>
      </div>

      <div className="wg-core-grid">
        <div className="wg-field">
          <label>{msg.xray.sniffingDestOverride}</label>
          <div className="wg-core-chip-group">
            {destOverrides.map((proto) => {
              const checked = values.sniffing_dest_override.includes(proto);
              return (
                <label
                  key={proto}
                  className={`wg-core-chip-toggle ${checked ? "is-checked" : ""}`.trim()}
                >
                  <input
                    id={`wg-core-sniff-dest-${proto}`}
                    type="checkbox"
                    checked={checked}
                    onChange={() => toggleDestOverride(proto)}
                  />
                  <span className="wg-mono">{proto}</span>
                </label>
              );
            })}
          </div>
        </div>
        <div className="wg-field" style={{ justifyContent: "flex-end" }}>
          <label className="wg-checkbox">
            <input
              id="wg-core-sniff-route-only"
              type="checkbox"
              checked={values.sniffing_route_only}
              onChange={(e) =>
                onChangeConfig(
                  setNestedConfigField(coreConfig, "sniffing", "route_only", e.target.checked)
                )
              }
            />
            {msg.xray.sniffingRouteOnly}
          </label>
        </div>
      </div>
    </section>
  );
}

function HAProxyFrontendsSection({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.haproxy.frontendsSection}</h4>
          <span className="wg-core-section-sub">{msg.haproxy.frontendsSectionSub}</span>
        </div>
      </div>

      <div className="wg-core-grid">
        <div className="wg-core-checkbox-row">
          <label className="wg-checkbox">
            <input
              id="wg-core-ha-bind-v4"
              type="checkbox"
              checked={values.bind_ipv4}
              onChange={(e) =>
                updateTopField(coreConfig, "bind_ipv4", e.target.checked, onChangeConfig)
              }
            />
            {msg.haproxy.bindIpv4}
          </label>
          <label className="wg-checkbox">
            <input
              id="wg-core-ha-bind-v6"
              type="checkbox"
              checked={values.bind_ipv6}
              onChange={(e) =>
                updateTopField(coreConfig, "bind_ipv6", e.target.checked, onChangeConfig)
              }
            />
            {msg.haproxy.bindIpv6}
          </label>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-ha-default-port">{msg.haproxy.defaultListenPort}</label>
          <input
            id="wg-core-ha-default-port"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={65535}
            value={values.default_listen_port}
            onChange={(e) =>
              updateTopField(
                coreConfig,
                "default_listen_port",
                parseOptionalInt(e.target.value),
                onChangeConfig
              )
            }
          />
        </div>
      </div>

      {!values.bind_ipv4 && !values.bind_ipv6 ? (
        <div className="wg-banner wg-banner-warn" role="alert">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span>{msg.haproxy.bindAtLeastOneWarn}</span>
          </div>
        </div>
      ) : null}
    </section>
  );
}

function HAProxyActiveRoutesTable({
  routes,
  msg
}: {
  routes: ReturnType<typeof computeActiveHAProxyRoutes>;
  msg: NodeCoreMessages;
}) {
  return (
    <div className="wg-field" style={{ marginTop: 4 }}>
      <label>{msg.haproxy.activeRoutesTitle}</label>
      {routes.length === 0 ? (
        <div className="wg-empty" style={{ padding: "12px 10px" }}>
          {msg.haproxy.activeRoutesEmpty}
        </div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table wg-detail-table" data-testid="wg-core-haproxy-routes">
            <thead>
              <tr>
                <th>{msg.haproxy.colChain}</th>
                <th>{msg.haproxy.colEntryPort}</th>
                <th>{msg.haproxy.colDownstreamSni}</th>
                <th>{msg.haproxy.colTarget}</th>
              </tr>
            </thead>
            <tbody>
              {routes.map((route) => (
                <tr key={route.chainId}>
                  <td className="wg-mono">{route.chainLabel || route.chainName}</td>
                  <td className="wg-mono">:{route.entryPort}</td>
                  <td className="wg-mono">
                    {route.downstreamSni ? (
                      route.downstreamSni
                    ) : (
                      <span className="wg-muted">{msg.haproxy.sniDirectPassthrough}</span>
                    )}
                  </td>
                  <td className="wg-mono">
                    <span>{route.targetNodeName}</span>{" "}
                    <span className="wg-infra-pill is-info">{route.transitFamily}</span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function HAProxyRoutingSection({
  nodeId,
  values,
  coreConfig,
  chains,
  nodes,
  renderedConfig,
  msg,
  onChangeConfig
}: {
  nodeId: number;
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  chains: ChainDTO[];
  nodes?: NodeDTO[];
  renderedConfig?: string;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  const routes = useMemo(
    () =>
      computeActiveHAProxyRoutes({
        nodeId,
        chains,
        defaultListenPort: values.default_listen_port,
        renderedConfig,
        nodes
      }),
    [chains, nodeId, nodes, renderedConfig, values.default_listen_port]
  );

  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.haproxy.routingSection}</h4>
          <span className="wg-core-section-sub">{msg.haproxy.routingSectionSub}</span>
        </div>
      </div>

      <div className="wg-field">
        <label htmlFor="wg-core-ha-sni-mode">{msg.haproxy.sniRoutingMode}</label>
        <Select
          id="wg-core-ha-sni-mode"
          value={values.sni_routing_mode}
          options={[
            { value: "auto", label: msg.haproxy.sniAuto },
            { value: "always", label: msg.haproxy.sniAlways },
            { value: "off", label: msg.haproxy.sniOff }
          ]}
          onChange={(val) =>
            updateTopField(coreConfig, "sni_routing_mode", val, onChangeConfig)
          }
        />
      </div>

      <div className="wg-core-checkbox-row">
        <label className="wg-checkbox">
          <input
            id="wg-core-ha-proxy-v2"
            type="checkbox"
            checked={values.send_proxy_v2}
            onChange={(e) =>
              updateTopField(coreConfig, "send_proxy_v2", e.target.checked, onChangeConfig)
            }
          />
          {msg.haproxy.sendProxyV2}
        </label>
        <label className="wg-checkbox">
          <input
            id="wg-core-ha-tcpka"
            type="checkbox"
            checked={values.tcpka}
            onChange={(e) =>
              updateTopField(coreConfig, "tcpka", e.target.checked, onChangeConfig)
            }
          />
          {msg.haproxy.tcpka}
        </label>
        <label className="wg-checkbox">
          <input
            id="wg-core-ha-splice"
            type="checkbox"
            checked={values.splice_auto}
            onChange={(e) =>
              updateTopField(coreConfig, "splice_auto", e.target.checked, onChangeConfig)
            }
          />
          {msg.haproxy.spliceAuto}
        </label>
        <label className="wg-checkbox">
          <input
            id="wg-core-ha-dontlognull"
            type="checkbox"
            checked={values.dontlognull}
            onChange={(e) =>
              updateTopField(coreConfig, "dontlognull", e.target.checked, onChangeConfig)
            }
          />
          {msg.haproxy.dontlognull}
        </label>
        <label className="wg-checkbox">
          <input
            id="wg-core-ha-tcplog"
            type="checkbox"
            checked={values.tcplog}
            onChange={(e) =>
              updateTopField(coreConfig, "tcplog", e.target.checked, onChangeConfig)
            }
          />
          {msg.haproxy.tcplog}
        </label>
      </div>

      <HAProxyActiveRoutesTable routes={routes} msg={msg} />
    </section>
  );
}

function HAProxyLimitsSection({
  values,
  coreConfig,
  msg,
  onChangeConfig
}: {
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.haproxy.limitsSection}</h4>
          <span className="wg-core-section-sub">{msg.haproxy.limitsSectionSub}</span>
        </div>
      </div>

      <div className="wg-core-grid-3">
        <div className="wg-field">
          <label htmlFor="wg-core-ha-maxconn">{msg.haproxy.maxconn}</label>
          <input
            id="wg-core-ha-maxconn"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={1000000}
            value={values.maxconn}
            onChange={(e) =>
              updateTopField(
                coreConfig,
                "maxconn",
                parseOptionalInt(e.target.value),
                onChangeConfig
              )
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-ha-timeout-connect">{msg.haproxy.timeoutConnectMs}</label>
          <input
            id="wg-core-ha-timeout-connect"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={600000}
            value={values.timeout_connect_ms}
            onChange={(e) =>
              updateTopField(
                coreConfig,
                "timeout_connect_ms",
                parseOptionalInt(e.target.value),
                onChangeConfig
              )
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-ha-timeout-client">{msg.haproxy.timeoutClientSec}</label>
          <input
            id="wg-core-ha-timeout-client"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={86400}
            value={values.timeout_client_sec}
            onChange={(e) =>
              updateTopField(
                coreConfig,
                "timeout_client_sec",
                parseOptionalInt(e.target.value),
                onChangeConfig
              )
            }
          />
        </div>
      </div>

      <div className="wg-core-grid">
        <div className="wg-field">
          <label htmlFor="wg-core-ha-timeout-server">{msg.haproxy.timeoutServerSec}</label>
          <input
            id="wg-core-ha-timeout-server"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={86400}
            value={values.timeout_server_sec}
            onChange={(e) =>
              updateTopField(
                coreConfig,
                "timeout_server_sec",
                parseOptionalInt(e.target.value),
                onChangeConfig
              )
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-core-ha-timeout-tunnel">{msg.haproxy.timeoutTunnelSec}</label>
          <input
            id="wg-core-ha-timeout-tunnel"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={86400}
            value={values.timeout_tunnel_sec}
            onChange={(e) =>
              updateTopField(
                coreConfig,
                "timeout_tunnel_sec",
                parseOptionalInt(e.target.value),
                onChangeConfig
              )
            }
          />
        </div>
      </div>
    </section>
  );
}

function GenericCoreFieldInput({
  field,
  rawValue,
  onChange
}: {
  field: CoreFieldMetadataDTO;
  rawValue: unknown;
  onChange: (val: unknown) => void;
}) {
  const inputId = `wg-core-dyn-${field.name}`;
  if (field.type === "boolean") {
    const checked = typeof rawValue === "boolean" ? rawValue : Boolean(field.default);
    return (
      <label className="wg-checkbox">
        <input
          id={inputId}
          type="checkbox"
          checked={checked}
          onChange={(e) => onChange(e.target.checked)}
        />
        {field.label}
      </label>
    );
  }
  if (field.options && field.options.length > 0) {
    const val =
      typeof rawValue === "string"
        ? rawValue
        : typeof field.default === "string"
          ? field.default
          : "";
    return (
      <div className="wg-field">
        <label htmlFor={inputId}>{field.label}</label>
        <Select id={inputId} value={val} options={field.options} onChange={onChange} />
      </div>
    );
  }
  if (field.type === "integer") {
    const numVal =
      typeof rawValue === "number"
        ? String(rawValue)
        : typeof field.default === "number"
          ? String(field.default)
          : "";
    return (
      <div className="wg-field">
        <label htmlFor={inputId}>{field.label}</label>
        <input
          id={inputId}
          className="wg-input wg-mono"
          type="number"
          value={numVal}
          onChange={(e) => onChange(parseOptionalInt(e.target.value))}
        />
      </div>
    );
  }
  const strVal = typeof rawValue === "string" ? rawValue : "";
  return (
    <div className="wg-field">
      <label htmlFor={inputId}>{field.label}</label>
      <input
        id={inputId}
        className="wg-input wg-mono"
        value={strVal}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}

function GenericCoreFieldsSection({
  coreSpec,
  coreConfig,
  msg,
  onChangeConfig
}: {
  coreSpec?: CoreSpecDTO;
  coreConfig: Record<string, unknown>;
  msg: NodeCoreMessages;
  onChangeConfig: (next: Record<string, unknown>) => void;
}) {
  const fields = coreSpec?.fields ?? [];
  return (
    <section className="wg-core-section">
      <div className="wg-core-section-head">
        <div>
          <h4 className="wg-core-section-title">{msg.generic.dynamicSectionTitle}</h4>
          <span className="wg-core-section-sub">{msg.generic.dynamicSectionSub}</span>
        </div>
      </div>
      {fields.length === 0 ? (
        <span className="wg-field-hint">{msg.generic.noFieldsHint}</span>
      ) : (
        <div className="wg-core-grid">
          {fields.map((field) => (
            <GenericCoreFieldInput
              key={field.name}
              field={field}
              rawValue={coreConfig[field.name]}
              onChange={(val) => updateTopField(coreConfig, field.name, val, onChangeConfig)}
            />
          ))}
        </div>
      )}
    </section>
  );
}

export function NodeCoreForm(props: NodeCoreFormProps) {
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);

  const xrayValues = useMemo(
    () => resolveXrayFormValues(props.node, props.coreConfig),
    [props.node, props.coreConfig]
  );
  const haproxyValues = useMemo(
    () => resolveHAProxyFormValues(props.coreConfig),
    [props.coreConfig]
  );

  return (
    <div className="wg-core-form">
      {props.hasJsonError ? (
        <div className="wg-banner wg-banner-warn" role="status">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span>{msg.editor.jsonBannerFormFallback}</span>
          </div>
        </div>
      ) : null}

      {props.coreType === "xray" ? (
        <>
          <XrayTransportSection
            values={xrayValues}
            coreConfig={props.coreConfig}
            msg={msg}
            onChangeConfig={props.onChangeConfig}
          />
          <XrayRealitySection
            node={props.node}
            values={xrayValues}
            coreConfig={props.coreConfig}
            msg={msg}
            api={props.api}
            onChangeConfig={props.onChangeConfig}
            onNodeKeysUpdated={props.onNodeKeysUpdated}
          />
          <XrayKeepaliveSection
            values={xrayValues}
            coreConfig={props.coreConfig}
            msg={msg}
            onChangeConfig={props.onChangeConfig}
          />
          <XrayRoutingSniffingSection
            values={xrayValues}
            coreConfig={props.coreConfig}
            msg={msg}
            onChangeConfig={props.onChangeConfig}
          />
        </>
      ) : props.coreType === "haproxy" ? (
        <>
          <HAProxyFrontendsSection
            values={haproxyValues}
            coreConfig={props.coreConfig}
            msg={msg}
            onChangeConfig={props.onChangeConfig}
          />
          <HAProxyRoutingSection
            nodeId={props.node.id}
            values={haproxyValues}
            coreConfig={props.coreConfig}
            chains={props.chains ?? []}
            nodes={props.nodes}
            renderedConfig={props.renderedConfig}
            msg={msg}
            onChangeConfig={props.onChangeConfig}
          />
          <HAProxyLimitsSection
            values={haproxyValues}
            coreConfig={props.coreConfig}
            msg={msg}
            onChangeConfig={props.onChangeConfig}
          />
        </>
      ) : (
        <GenericCoreFieldsSection
          coreSpec={props.coreSpec}
          coreConfig={props.coreConfig}
          msg={msg}
          onChangeConfig={props.onChangeConfig}
        />
      )}
    </div>
  );
}
