import { FormField, SecretInput, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { IngressBuilderState } from '../model/ingressSerializer';

const SS_CIPHERS = [
  '2022-blake3-aes-256-gcm',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-chacha20-poly1305',
  'aes-256-gcm',
  'aes-128-gcm',
  'chacha20-ietf-poly1305',
] as const;

export interface IngressProtocolFieldsProps {
  state: IngressBuilderState;
  onUpdate: <K extends keyof IngressBuilderState>(key: K, value: IngressBuilderState[K]) => void;
}

export function IngressProtocolFields({ state, onUpdate }: IngressProtocolFieldsProps) {
  const { t } = useI18n();

  if (state.protocol === 'vless') {
    return (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id="ing-vless-uuid" label={t('gateways.fieldUuid')} required className="sm:col-span-2">
          <TextInput
            id="ing-vless-uuid"
            monospace
            placeholder={t('gateways.placeholderUuid')}
            value={state.uuid}
            onChange={(e) => onUpdate('uuid', e.target.value)}
          />
        </FormField>
        <FormField id="ing-vless-transport" label={t('gateways.fieldTransport')}>
          <Select
            id="ing-vless-transport"
            value={state.transport}
            onChange={(e) => onUpdate('transport', e.target.value as IngressBuilderState['transport'])}
          >
            <option value="xhttp">xhttp</option>
            <option value="tcp">tcp</option>
            <option value="ws">ws</option>
            <option value="grpc">grpc</option>
          </Select>
        </FormField>
        <FormField id="ing-vless-security" label={t('gateways.fieldSecurity')}>
          <Select
            id="ing-vless-security"
            value={state.security}
            onChange={(e) => onUpdate('security', e.target.value as IngressBuilderState['security'])}
          >
            <option value="reality">reality</option>
            <option value="tls">tls</option>
            <option value="none">none</option>
          </Select>
        </FormField>
        {state.security !== 'none' ? (
          <>
            <FormField id="ing-vless-sni" label={t('gateways.fieldSni')}>
              <TextInput
                id="ing-vless-sni"
                monospace
                placeholder={t('gateways.placeholderSni')}
                value={state.sni}
                onChange={(e) => onUpdate('sni', e.target.value)}
              />
            </FormField>
            <FormField id="ing-vless-fp" label={t('gateways.fieldFingerprint')}>
              <TextInput
                id="ing-vless-fp"
                monospace
                placeholder={t('gateways.placeholderFp')}
                value={state.fp}
                onChange={(e) => onUpdate('fp', e.target.value)}
              />
            </FormField>
          </>
        ) : null}
        {state.security === 'reality' ? (
          <>
            <FormField id="ing-vless-pbk" label={t('gateways.fieldRealityPbk')} required>
              <TextInput
                id="ing-vless-pbk"
                monospace
                placeholder={t('gateways.placeholderPbk')}
                value={state.pbk}
                onChange={(e) => onUpdate('pbk', e.target.value)}
              />
            </FormField>
            <FormField
              id="ing-vless-sid"
              label={t('gateways.fieldShortId')}
              optional
              optionalLabel={t('common.optional')}
            >
              <TextInput
                id="ing-vless-sid"
                monospace
                placeholder={t('gateways.placeholderSid')}
                value={state.sid}
                onChange={(e) => onUpdate('sid', e.target.value)}
              />
            </FormField>
          </>
        ) : null}
        {state.transport === 'ws' || state.transport === 'xhttp' ? (
          <FormField id="ing-vless-path" label={t('gateways.fieldPath')}>
            <TextInput
              id="ing-vless-path"
              monospace
              placeholder={t('gateways.placeholderPath')}
              value={state.path}
              onChange={(e) => onUpdate('path', e.target.value)}
            />
          </FormField>
        ) : null}
        {state.transport === 'grpc' ? (
          <FormField id="ing-vless-svc" label={t('gateways.fieldGrpcService')}>
            <TextInput
              id="ing-vless-svc"
              monospace
              placeholder={t('gateways.placeholderGrpcService')}
              value={state.serviceName}
              onChange={(e) => onUpdate('serviceName', e.target.value)}
            />
          </FormField>
        ) : null}
        {state.transport === 'tcp' && state.security !== 'none' ? (
          <FormField
            id="ing-vless-flow"
            label={t('gateways.fieldFlow')}
            optional
            optionalLabel={t('common.optional')}
          >
            <Select id="ing-vless-flow" value={state.flow} onChange={(e) => onUpdate('flow', e.target.value)}>
              <option value="">{t('common.none')}</option>
              <option value="xtls-rprx-vision">xtls-rprx-vision</option>
            </Select>
          </FormField>
        ) : null}
      </div>
    );
  }

  if (state.protocol === 'shadowsocks') {
    return (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id="ing-ss-cipher" label={t('gateways.fieldCipher')}>
          <Select
            id="ing-ss-cipher"
            value={state.cipher}
            onChange={(e) => onUpdate('cipher', e.target.value)}
          >
            {SS_CIPHERS.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>
        </FormField>
        <FormField id="ing-ss-pass" label={t('gateways.fieldPasswordPsk')} required>
          <SecretInput
            id="ing-ss-pass"
            revealLabel={t('common.revealSecret')}
            hideLabel={t('common.hideSecret')}
            placeholder={t('gateways.placeholderPassword')}
            value={state.password}
            onChange={(e) => onUpdate('password', e.target.value)}
          />
        </FormField>
      </div>
    );
  }

  if (state.protocol === 'vmess') {
    return (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id="ing-vmess-uuid" label={t('gateways.fieldUuid')} required className="sm:col-span-2">
          <TextInput
            id="ing-vmess-uuid"
            monospace
            placeholder={t('gateways.placeholderUuid')}
            value={state.uuid}
            onChange={(e) => onUpdate('uuid', e.target.value)}
          />
        </FormField>
        <FormField id="ing-vmess-net" label={t('gateways.fieldTransport')}>
          <Select
            id="ing-vmess-net"
            value={state.transport}
            onChange={(e) => onUpdate('transport', e.target.value as IngressBuilderState['transport'])}
          >
            <option value="tcp">tcp</option>
            <option value="ws">ws</option>
            <option value="grpc">grpc</option>
          </Select>
        </FormField>
        <FormField id="ing-vmess-sec" label={t('gateways.fieldTls')}>
          <Select
            id="ing-vmess-sec"
            value={state.security}
            onChange={(e) => onUpdate('security', e.target.value as IngressBuilderState['security'])}
          >
            <option value="tls">tls</option>
            <option value="none">none</option>
          </Select>
        </FormField>
        {state.security === 'tls' ? (
          <FormField id="ing-vmess-sni" label={t('gateways.fieldSni')}>
            <TextInput
              id="ing-vmess-sni"
              monospace
              placeholder={t('gateways.placeholderSni')}
              value={state.sni}
              onChange={(e) => onUpdate('sni', e.target.value)}
            />
          </FormField>
        ) : null}
        {state.transport === 'ws' ? (
          <FormField id="ing-vmess-path" label={t('gateways.fieldWsPath')}>
            <TextInput
              id="ing-vmess-path"
              monospace
              placeholder={t('gateways.placeholderPath')}
              value={state.path}
              onChange={(e) => onUpdate('path', e.target.value)}
            />
          </FormField>
        ) : null}
      </div>
    );
  }

  if (state.protocol === 'trojan') {
    return (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField
          id="ing-trojan-pass"
          label={t('gateways.fieldPassword')}
          required
          className="sm:col-span-2"
        >
          <SecretInput
            id="ing-trojan-pass"
            revealLabel={t('common.revealSecret')}
            hideLabel={t('common.hideSecret')}
            placeholder={t('gateways.placeholderPassword')}
            value={state.password}
            onChange={(e) => onUpdate('password', e.target.value)}
          />
        </FormField>
        <FormField id="ing-trojan-sni" label={t('gateways.fieldTlsSni')}>
          <TextInput
            id="ing-trojan-sni"
            monospace
            placeholder={t('gateways.placeholderSni')}
            value={state.sni}
            onChange={(e) => onUpdate('sni', e.target.value)}
          />
        </FormField>
        <FormField id="ing-trojan-alpn" label={t('gateways.fieldAlpn')}>
          <TextInput
            id="ing-trojan-alpn"
            monospace
            placeholder={t('gateways.placeholderAlpn')}
            value={state.alpn}
            onChange={(e) => onUpdate('alpn', e.target.value)}
          />
        </FormField>
      </div>
    );
  }

  if (state.protocol === 'wireguard') {
    return (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField
          id="ing-wg-priv"
          label={t('gateways.fieldWgPrivateKey')}
          required
          className="sm:col-span-2"
        >
          <SecretInput
            id="ing-wg-priv"
            revealLabel={t('common.revealSecret')}
            hideLabel={t('common.hideSecret')}
            placeholder={t('gateways.placeholderWgPrivateKey')}
            value={state.wgPrivateKey}
            onChange={(e) => onUpdate('wgPrivateKey', e.target.value)}
          />
        </FormField>
        <FormField id="ing-wg-pub" label={t('gateways.fieldWgPublicKey')} required className="sm:col-span-2">
          <TextInput
            id="ing-wg-pub"
            monospace
            placeholder={t('gateways.placeholderWgPublicKey')}
            value={state.wgPublicKey}
            onChange={(e) => onUpdate('wgPublicKey', e.target.value)}
          />
        </FormField>
        <FormField id="ing-wg-addr" label={t('gateways.fieldWgAddress')} required>
          <TextInput
            id="ing-wg-addr"
            monospace
            placeholder={t('gateways.placeholderWgAddress')}
            value={state.wgAddress}
            onChange={(e) => onUpdate('wgAddress', e.target.value)}
          />
        </FormField>
        <FormField id="ing-wg-mtu" label={t('gateways.fieldWgMtu')}>
          <TextInput
            id="ing-wg-mtu"
            monospace
            placeholder={t('gateways.placeholderWgMtu')}
            value={state.wgMtu}
            onChange={(e) => onUpdate('wgMtu', e.target.value)}
          />
        </FormField>
      </div>
    );
  }

  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
      {state.protocol === 'http' ? (
        <FormField id="ing-http-scheme" label={t('gateways.fieldScheme')}>
          <Select
            id="ing-http-scheme"
            value={state.httpScheme}
            onChange={(e) => onUpdate('httpScheme', e.target.value as 'https' | 'http')}
          >
            <option value="https">https</option>
            <option value="http">http</option>
          </Select>
        </FormField>
      ) : null}
      <FormField
        id="ing-proxy-user"
        label={t('gateways.fieldUsername')}
        optional
        optionalLabel={t('common.optional')}
      >
        <TextInput
          id="ing-proxy-user"
          monospace
          placeholder={t('gateways.placeholderUsername')}
          value={state.username}
          onChange={(e) => onUpdate('username', e.target.value)}
        />
      </FormField>
      <FormField
        id="ing-proxy-pass"
        label={t('gateways.fieldPassword')}
        optional
        optionalLabel={t('common.optional')}
      >
        <SecretInput
          id="ing-proxy-pass"
          revealLabel={t('common.revealSecret')}
          hideLabel={t('common.hideSecret')}
          placeholder={t('gateways.placeholderPassword')}
          value={state.password}
          onChange={(e) => onUpdate('password', e.target.value)}
        />
      </FormField>
    </div>
  );
}
