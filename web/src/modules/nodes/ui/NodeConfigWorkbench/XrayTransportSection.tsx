import { FormField, InlineAlertBanner, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  setXhttpDownloadEnabledConfig,
  updateTopConfigField,
  type XrayResolvedConfig,
} from '../../model/nodeCoreModel';

export interface XrayTransportSectionProps {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XrayTransportSection({ values, coreConfig, onChangeConfig }: XrayTransportSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));
  const showXhttpFields = values.client_transport === 'xhttp' || values.transit_transport === 'xhttp';

  return (
    <section id="sec-transport" className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.xrayForm.transportTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.xrayForm.transportSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-4">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
          <FormField id="core-xray-client-transport" label={t('cores.xrayForm.clientTransport')}>
            <Select
              id="core-xray-client-transport"
              value={values.client_transport}
              onChange={(e) => {
                const nextTransport = e.target.value;
                const withTransport = updateTopConfigField(coreConfig, 'client_transport', nextTransport);
                onChangeConfig(
                  nextTransport !== 'xhttp' && values.xhttp_download.enabled
                    ? setXhttpDownloadEnabledConfig(withTransport, false)
                    : withTransport,
                );
              }}
            >
              <option value="xhttp">XHTTP</option>
              <option value="vision">VLESS Vision (TCP)</option>
              <option value="ws">WebSocket</option>
              <option value="grpc">gRPC</option>
              <option value="httpupgrade">HTTPUpgrade</option>
            </Select>
          </FormField>

          <FormField id="core-xray-transit-transport" label={t('cores.xrayForm.transitTransport')}>
            <Select
              id="core-xray-transit-transport"
              value={values.transit_transport}
              onChange={(e) => update('transit_transport', e.target.value)}
            >
              <option value="xhttp">XHTTP</option>
              <option value="vision">VLESS Vision</option>
            </Select>
          </FormField>

          <FormField id="core-xray-fingerprint" label={t('cores.xrayForm.clientFingerprint')}>
            <Select
              id="core-xray-fingerprint"
              value={values.client_fingerprint}
              onChange={(e) => update('client_fingerprint', e.target.value)}
            >
              <option value="firefox">Firefox (default)</option>
              <option value="chrome">Chrome</option>
              <option value="safari">Safari</option>
              <option value="ios">iOS</option>
              <option value="android">Android</option>
              <option value="edge">Edge</option>
              <option value="random">Random</option>
              <option value="randomized">Randomized</option>
            </Select>
          </FormField>
        </div>

        {values.security_mode === 'none' && values.client_transport === 'vision' ? (
          <InlineAlertBanner severity="error" message={t('cores.xrayForm.noneVisionIncompatibleBanner')} />
        ) : null}

        {showXhttpFields ? (
          <div
            className={
              values.security_mode === 'reality'
                ? 'grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-5'
                : 'grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4'
            }
          >
            <FormField id="core-xray-xhttp-path" label={t('cores.xrayForm.xhttpPath')}>
              <TextInput
                id="core-xray-xhttp-path"
                monospace
                value={values.xhttp_path}
                onChange={(e) => update('xhttp_path', e.target.value)}
              />
            </FormField>
            <FormField id="core-xray-xhttp-mode" label={t('cores.xrayForm.xhttpMode')}>
              <Select
                id="core-xray-xhttp-mode"
                value={values.xhttp_mode}
                onChange={(e) => update('xhttp_mode', e.target.value)}
              >
                <option value="auto">auto</option>
                <option value="packet-up">packet-up</option>
                <option value="stream-up">stream-up</option>
                <option value="stream-one">stream-one</option>
              </Select>
            </FormField>
            <FormField id="core-xray-xhttp-host" label={t('cores.xrayForm.xhttpHost')}>
              <TextInput
                id="core-xray-xhttp-host"
                monospace
                placeholder={t('cores.xrayForm.xhttpHostPlaceholder')}
                value={values.xhttp_host}
                onChange={(e) => update('xhttp_host', e.target.value)}
              />
            </FormField>
            <FormField id="core-xray-x-padding" label={t('cores.xrayForm.xPaddingBytes')}>
              <TextInput
                id="core-xray-x-padding"
                monospace
                value={values.x_padding_bytes}
                onChange={(e) => update('x_padding_bytes', e.target.value)}
              />
            </FormField>
            {values.security_mode === 'reality' ? (
              <FormField id="core-xray-spider-x" label={t('cores.xrayForm.spiderX')}>
                <TextInput
                  id="core-xray-spider-x"
                  monospace
                  value={values.spider_x}
                  onChange={(e) => update('spider_x', e.target.value)}
                />
              </FormField>
            ) : null}
          </div>
        ) : null}

        {values.client_transport === 'ws' ? (
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <FormField id="core-xray-ws-path" label={t('cores.xrayForm.wsPath')}>
              <TextInput
                id="core-xray-ws-path"
                monospace
                value={values.ws_path}
                onChange={(e) => update('ws_path', e.target.value)}
              />
            </FormField>
            <FormField id="core-xray-ws-host" label={t('cores.xrayForm.wsHost')}>
              <TextInput
                id="core-xray-ws-host"
                monospace
                value={values.ws_host}
                onChange={(e) => update('ws_host', e.target.value)}
              />
            </FormField>
          </div>
        ) : null}

        {values.client_transport === 'grpc' ? (
          <FormField id="core-xray-grpc-service" label={t('cores.xrayForm.grpcServiceName')}>
            <TextInput
              id="core-xray-grpc-service"
              monospace
              value={values.grpc_service_name}
              onChange={(e) => update('grpc_service_name', e.target.value)}
            />
          </FormField>
        ) : null}

        {values.client_transport === 'httpupgrade' ? (
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <FormField id="core-xray-hu-path" label={t('cores.xrayForm.httpupgradePath')}>
              <TextInput
                id="core-xray-hu-path"
                monospace
                value={values.httpupgrade_path}
                onChange={(e) => update('httpupgrade_path', e.target.value)}
              />
            </FormField>
            <FormField id="core-xray-hu-host" label={t('cores.xrayForm.httpupgradeHost')}>
              <TextInput
                id="core-xray-hu-host"
                monospace
                value={values.httpupgrade_host}
                onChange={(e) => update('httpupgrade_host', e.target.value)}
              />
            </FormField>
          </div>
        ) : null}
      </div>
    </section>
  );
}
