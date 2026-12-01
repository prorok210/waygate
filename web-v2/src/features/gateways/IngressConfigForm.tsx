import { useState } from 'react';
import type { UpstreamProtocol } from '../../api/types';
import {
  Button,
  FormField,
  IngressProtocolBadge,
  InlineAlertBanner,
  SecretInput,
  Select,
  StatusBadge,
  TextInput,
} from '../../components/ui';
import { cn } from '../../lib/cn';
import { createDefaultIngressState, serializeIngressConfig } from './ingressSerializer';
import type { IngressBuilderState } from './ingressSerializer';

export interface IngressConfigFormProps {
  initialProtocol?: UpstreamProtocol;
  onGenerateRawConfig: (rawConfig: string, protocol: UpstreamProtocol) => void;
  className?: string;
}

const ALL_PROTOCOLS: ReadonlyArray<UpstreamProtocol> = [
  'vless',
  'shadowsocks',
  'vmess',
  'trojan',
  'wireguard',
  'socks',
  'http',
];

const SS_CIPHERS = [
  '2022-blake3-aes-256-gcm',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-chacha20-poly1305',
  'aes-256-gcm',
  'aes-128-gcm',
  'chacha20-ietf-poly1305',
] as const;

export function IngressConfigForm({
  initialProtocol = 'vless',
  onGenerateRawConfig,
  className,
}: IngressConfigFormProps) {
  const [state, setState] = useState<IngressBuilderState>(() => createDefaultIngressState(initialProtocol));
  const [buildError, setBuildError] = useState<string | null>(null);

  const selectProtocol = (protocol: UpstreamProtocol) => {
    setBuildError(null);
    setState((prev) => ({
      ...createDefaultIngressState(protocol),
      host: prev.host || '198.51.100.40',
    }));
  };

  const update = <K extends keyof IngressBuilderState>(key: K, value: IngressBuilderState[K]) => {
    setBuildError(null);
    setState((prev) => ({ ...prev, [key]: value }));
  };

  const handleBuild = () => {
    const { raw, error } = serializeIngressConfig(state);
    if (error) {
      setBuildError(error);
      return;
    }
    setBuildError(null);
    onGenerateRawConfig(raw, state.protocol);
  };

  const isConfirmedNodeIngress = state.protocol === 'vless';

  return (
    <div
      className={cn(
        'waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-4',
        className,
      )}
    >
      {/* 7-Protocol Picker Strip */}
      <div className="flex flex-wrap items-center gap-1.5" role="radiogroup" aria-label="Ingress protocol">
        {ALL_PROTOCOLS.map((proto) => {
          const active = state.protocol === proto;
          return (
            <button
              key={proto}
              type="button"
              role="radio"
              aria-checked={active}
              onClick={() => selectProtocol(proto)}
              className={cn(
                'rounded-full p-0.5 transition-[box-shadow,opacity] duration-150',
                active ? 'ring-2 ring-[#9D86FF] opacity-100' : 'opacity-75 hover:opacity-100',
              )}
            >
              <IngressProtocolBadge protocol={proto} />
            </button>
          );
        })}
      </div>

      {/* Direction D Card Header with Honest Scope Badge */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/6 pb-3">
        <div className="flex items-center gap-2.5">
          <IngressProtocolBadge protocol={state.protocol} />
          <span className="type-table text-[#F8FAFC]">
            {state.protocol === 'vless'
              ? 'VLESS Inbound / Outbound'
              : state.protocol === 'shadowsocks'
                ? 'Shadowsocks Inbound'
                : state.protocol === 'vmess'
                  ? 'VMess Inbound'
                  : state.protocol === 'trojan'
                    ? 'Trojan Inbound'
                    : state.protocol === 'wireguard'
                      ? 'WireGuard Peer'
                      : state.protocol === 'socks'
                        ? 'SOCKS5 Proxy'
                        : 'HTTP / HTTPS Proxy'}
          </span>
        </div>

        <StatusBadge
          tone={isConfirmedNodeIngress ? 'teal' : 'muted'}
          label={isConfirmedNodeIngress ? 'Confirmed Node Ingress' : 'Gateway / Raw Ingress'}
          size="sm"
        />
      </div>

      {buildError ? (
        <div aria-hidden="true">
          <InlineAlertBanner severity="error" message={buildError} />
        </div>
      ) : null}

      {/* Common Endpoint Row */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <FormField id="ing-host" label="Host / IP (RFC 5737 or Domain)" required className="sm:col-span-2">
          <TextInput
            id="ing-host"
            monospace
            placeholder="198.51.100.40"
            value={state.host}
            onChange={(e) => update('host', e.target.value)}
          />
        </FormField>
        <FormField id="ing-port" label="Port" required>
          <TextInput
            id="ing-port"
            type="text"
            inputMode="numeric"
            monospace
            value={state.port}
            onChange={(e) => update('port', e.target.value)}
          />
        </FormField>
      </div>

      {/* Protocol-Specific Fields */}
      {state.protocol === 'vless' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="ing-vless-uuid" label="Client UUID" required className="sm:col-span-2">
            <TextInput
              id="ing-vless-uuid"
              monospace
              value={state.uuid}
              onChange={(e) => update('uuid', e.target.value)}
            />
          </FormField>
          <FormField id="ing-vless-transport" label="Transport">
            <Select
              id="ing-vless-transport"
              value={state.transport}
              onChange={(e) => update('transport', e.target.value as IngressBuilderState['transport'])}
            >
              <option value="xhttp">xhttp</option>
              <option value="tcp">tcp</option>
              <option value="ws">ws</option>
              <option value="grpc">grpc</option>
            </Select>
          </FormField>
          <FormField id="ing-vless-security" label="Security">
            <Select
              id="ing-vless-security"
              value={state.security}
              onChange={(e) => update('security', e.target.value as IngressBuilderState['security'])}
            >
              <option value="reality">reality</option>
              <option value="tls">tls</option>
              <option value="none">none</option>
            </Select>
          </FormField>
          {state.security !== 'none' ? (
            <>
              <FormField id="ing-vless-sni" label="SNI">
                <TextInput
                  id="ing-vless-sni"
                  monospace
                  placeholder="up.example.com"
                  value={state.sni}
                  onChange={(e) => update('sni', e.target.value)}
                />
              </FormField>
              <FormField id="ing-vless-fp" label="uTLS Fingerprint">
                <TextInput
                  id="ing-vless-fp"
                  monospace
                  value={state.fp}
                  onChange={(e) => update('fp', e.target.value)}
                />
              </FormField>
            </>
          ) : null}
          {state.security === 'reality' ? (
            <>
              <FormField id="ing-vless-pbk" label="REALITY Public Key" required>
                <TextInput
                  id="ing-vless-pbk"
                  monospace
                  value={state.pbk}
                  onChange={(e) => update('pbk', e.target.value)}
                />
              </FormField>
              <FormField id="ing-vless-sid" label="Short ID" optional>
                <TextInput
                  id="ing-vless-sid"
                  monospace
                  value={state.sid}
                  onChange={(e) => update('sid', e.target.value)}
                />
              </FormField>
            </>
          ) : null}
          {state.transport === 'ws' || state.transport === 'xhttp' ? (
            <FormField id="ing-vless-path" label="Path">
              <TextInput
                id="ing-vless-path"
                monospace
                value={state.path}
                onChange={(e) => update('path', e.target.value)}
              />
            </FormField>
          ) : null}
          {state.transport === 'grpc' ? (
            <FormField id="ing-vless-svc" label="gRPC Service Name">
              <TextInput
                id="ing-vless-svc"
                monospace
                value={state.serviceName}
                onChange={(e) => update('serviceName', e.target.value)}
              />
            </FormField>
          ) : null}
          {state.transport === 'tcp' && state.security !== 'none' ? (
            <FormField id="ing-vless-flow" label="Flow" optional>
              <Select id="ing-vless-flow" value={state.flow} onChange={(e) => update('flow', e.target.value)}>
                <option value="">None</option>
                <option value="xtls-rprx-vision">xtls-rprx-vision</option>
              </Select>
            </FormField>
          ) : null}
        </div>
      ) : state.protocol === 'shadowsocks' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="ing-ss-cipher" label="Cipher">
            <Select
              id="ing-ss-cipher"
              value={state.cipher}
              onChange={(e) => update('cipher', e.target.value)}
            >
              {SS_CIPHERS.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </FormField>
          <FormField id="ing-ss-pass" label="Password / PSK" required>
            <SecretInput
              id="ing-ss-pass"
              value={state.password}
              onChange={(e) => update('password', e.target.value)}
            />
          </FormField>
        </div>
      ) : state.protocol === 'vmess' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="ing-vmess-uuid" label="Client UUID" required className="sm:col-span-2">
            <TextInput
              id="ing-vmess-uuid"
              monospace
              value={state.uuid}
              onChange={(e) => update('uuid', e.target.value)}
            />
          </FormField>
          <FormField id="ing-vmess-net" label="Transport">
            <Select
              id="ing-vmess-net"
              value={state.transport}
              onChange={(e) => update('transport', e.target.value as IngressBuilderState['transport'])}
            >
              <option value="tcp">tcp</option>
              <option value="ws">ws</option>
              <option value="grpc">grpc</option>
            </Select>
          </FormField>
          <FormField id="ing-vmess-sec" label="TLS">
            <Select
              id="ing-vmess-sec"
              value={state.security}
              onChange={(e) => update('security', e.target.value as IngressBuilderState['security'])}
            >
              <option value="tls">tls</option>
              <option value="none">none</option>
            </Select>
          </FormField>
          {state.security === 'tls' ? (
            <FormField id="ing-vmess-sni" label="SNI">
              <TextInput
                id="ing-vmess-sni"
                monospace
                value={state.sni}
                onChange={(e) => update('sni', e.target.value)}
              />
            </FormField>
          ) : null}
          {state.transport === 'ws' ? (
            <FormField id="ing-vmess-path" label="WS Path">
              <TextInput
                id="ing-vmess-path"
                monospace
                value={state.path}
                onChange={(e) => update('path', e.target.value)}
              />
            </FormField>
          ) : null}
        </div>
      ) : state.protocol === 'trojan' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="ing-trojan-pass" label="Password" required className="sm:col-span-2">
            <SecretInput
              id="ing-trojan-pass"
              value={state.password}
              onChange={(e) => update('password', e.target.value)}
            />
          </FormField>
          <FormField id="ing-trojan-sni" label="TLS Server Name (SNI)">
            <TextInput
              id="ing-trojan-sni"
              monospace
              value={state.sni}
              onChange={(e) => update('sni', e.target.value)}
            />
          </FormField>
          <FormField id="ing-trojan-alpn" label="ALPN">
            <TextInput
              id="ing-trojan-alpn"
              monospace
              value={state.alpn}
              onChange={(e) => update('alpn', e.target.value)}
            />
          </FormField>
        </div>
      ) : state.protocol === 'wireguard' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="ing-wg-priv" label="Interface PrivateKey" required className="sm:col-span-2">
            <SecretInput
              id="ing-wg-priv"
              value={state.wgPrivateKey}
              onChange={(e) => update('wgPrivateKey', e.target.value)}
            />
          </FormField>
          <FormField id="ing-wg-pub" label="Peer PublicKey" required className="sm:col-span-2">
            <TextInput
              id="ing-wg-pub"
              monospace
              value={state.wgPublicKey}
              onChange={(e) => update('wgPublicKey', e.target.value)}
            />
          </FormField>
          <FormField id="ing-wg-addr" label="Interface Address" required>
            <TextInput
              id="ing-wg-addr"
              monospace
              value={state.wgAddress}
              onChange={(e) => update('wgAddress', e.target.value)}
            />
          </FormField>
          <FormField id="ing-wg-mtu" label="MTU">
            <TextInput
              id="ing-wg-mtu"
              monospace
              value={state.wgMtu}
              onChange={(e) => update('wgMtu', e.target.value)}
            />
          </FormField>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {state.protocol === 'http' ? (
            <FormField id="ing-http-scheme" label="Scheme">
              <Select
                id="ing-http-scheme"
                value={state.httpScheme}
                onChange={(e) => update('httpScheme', e.target.value as 'https' | 'http')}
              >
                <option value="https">https</option>
                <option value="http">http</option>
              </Select>
            </FormField>
          ) : null}
          <FormField id="ing-proxy-user" label="Username" optional>
            <TextInput
              id="ing-proxy-user"
              monospace
              value={state.username}
              onChange={(e) => update('username', e.target.value)}
            />
          </FormField>
          <FormField id="ing-proxy-pass" label="Password" optional>
            <SecretInput
              id="ing-proxy-pass"
              value={state.password}
              onChange={(e) => update('password', e.target.value)}
            />
          </FormField>
        </div>
      )}

      {buildError ? <InlineAlertBanner severity="error" message={buildError} /> : null}

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-white/6 pt-3">
        <span className="type-meta text-[#8B8FA3]">
          {isConfirmedNodeIngress
            ? 'Supported on node inbounds and External Gateways.'
            : 'Native on External Gateways (/gateways); node inbounds require Raw Xray JSON.'}
        </span>
        <Button variant="secondary" size="sm" onClick={handleBuild}>
          Apply to Raw Config
        </Button>
      </div>
    </div>
  );
}
