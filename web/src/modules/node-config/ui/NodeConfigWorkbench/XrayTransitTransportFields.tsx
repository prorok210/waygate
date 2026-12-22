import { FormField, InlineAlertBanner, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { updateTopConfigField, type XrayResolvedConfig } from '../../model/nodeCoreModel';

export interface XrayTransitTransportFieldsProps {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XrayTransitTransportFields({
  values,
  coreConfig,
  onChangeConfig,
}: XrayTransitTransportFieldsProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  if (values.transit_transport === 'vision') {
    return (
      <div className="flex flex-col gap-2" data-testid="xray-transit-transport-vision">
        {values.transit_security_mode === 'none' ? (
          <InlineAlertBanner
            severity="error"
            message={t('cores.xrayForm.validationTransitNoneVisionIncompatible')}
          />
        ) : (
          <p className="type-meta text-fg-muted">{t('cores.xrayForm.transitTransportVisionHint')}</p>
        )}
      </div>
    );
  }

  if (values.transit_transport === 'ws') {
    return (
      <div
        className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-3.5"
        data-testid="xray-transit-transport-ws"
      >
        <p className="type-meta text-fg-muted">{t('cores.xrayForm.transitTransportWsHint')}</p>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="core-xray-transit-ws-path" label={t('cores.xrayForm.transitWsPath')}>
            <TextInput
              id="core-xray-transit-ws-path"
              monospace
              placeholder="/ws"
              value={values.transit_ws_path}
              onChange={(e) => update('transit_ws_path', e.target.value)}
            />
          </FormField>
          <FormField id="core-xray-transit-ws-host" label={t('cores.xrayForm.transitWsHost')}>
            <TextInput
              id="core-xray-transit-ws-host"
              monospace
              placeholder="edge.example.com"
              value={values.transit_ws_host}
              onChange={(e) => update('transit_ws_host', e.target.value)}
            />
          </FormField>
        </div>
      </div>
    );
  }

  if (values.transit_transport === 'grpc') {
    return (
      <div
        className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-3.5"
        data-testid="xray-transit-transport-grpc"
      >
        <p className="type-meta text-fg-muted">{t('cores.xrayForm.transitTransportGrpcHint')}</p>
        <FormField id="core-xray-transit-grpc-service" label={t('cores.xrayForm.transitGrpcServiceName')}>
          <TextInput
            id="core-xray-transit-grpc-service"
            monospace
            placeholder="grpc"
            value={values.transit_grpc_service_name}
            onChange={(e) => update('transit_grpc_service_name', e.target.value)}
          />
        </FormField>
      </div>
    );
  }

  if (values.transit_transport === 'httpupgrade') {
    return (
      <div
        className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-3.5"
        data-testid="xray-transit-transport-httpupgrade"
      >
        <p className="type-meta text-fg-muted">{t('cores.xrayForm.transitTransportHttpUpgradeHint')}</p>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="core-xray-transit-hu-path" label={t('cores.xrayForm.transitHttpUpgradePath')}>
            <TextInput
              id="core-xray-transit-hu-path"
              monospace
              placeholder="/httpupgrade"
              value={values.transit_httpupgrade_path}
              onChange={(e) => update('transit_httpupgrade_path', e.target.value)}
            />
          </FormField>
          <FormField id="core-xray-transit-hu-host" label={t('cores.xrayForm.transitHttpUpgradeHost')}>
            <TextInput
              id="core-xray-transit-hu-host"
              monospace
              placeholder="edge.example.com"
              value={values.transit_httpupgrade_host}
              onChange={(e) => update('transit_httpupgrade_host', e.target.value)}
            />
          </FormField>
        </div>
      </div>
    );
  }

  return (
    <div
      className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input/40 p-3.5"
      data-testid="xray-transit-transport-xhttp"
    >
      <p className="type-meta text-fg-muted">{t('cores.xrayForm.transitTransportXhttpHint')}</p>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <FormField id="core-xray-transit-xhttp-path" label={t('cores.xrayForm.transitXhttpPath')}>
          <TextInput
            id="core-xray-transit-xhttp-path"
            monospace
            placeholder={values.xhttp_path || '/xhttp'}
            value={values.transit_xhttp_path}
            onChange={(e) => update('transit_xhttp_path', e.target.value)}
          />
        </FormField>
        <FormField id="core-xray-transit-xhttp-mode" label={t('cores.xrayForm.transitXhttpMode')}>
          <Select
            id="core-xray-transit-xhttp-mode"
            value={values.transit_xhttp_mode}
            onChange={(e) => update('transit_xhttp_mode', e.target.value)}
          >
            <option value="">{t('nodes.coreTab.autoValue')}</option>
            <option value="auto">auto</option>
            <option value="packet-up">packet-up</option>
            <option value="stream-up">stream-up</option>
            <option value="stream-one">stream-one</option>
          </Select>
        </FormField>
        <FormField id="core-xray-transit-xhttp-host" label={t('cores.xrayForm.transitXhttpHost')}>
          <TextInput
            id="core-xray-transit-xhttp-host"
            monospace
            placeholder="edge.example.com"
            value={values.transit_xhttp_host}
            onChange={(e) => update('transit_xhttp_host', e.target.value)}
          />
        </FormField>
      </div>
    </div>
  );
}
