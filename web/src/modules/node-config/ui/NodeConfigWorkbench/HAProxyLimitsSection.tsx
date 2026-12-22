import { parseOptionalUnsignedInt } from '@/common/numericInput';
import { FormField } from '@/common/ui';
import { useI18n } from '@/i18n';
import { updateTopConfigField, type HAProxyResolvedConfig } from '../../model/nodeCoreModel';
import { UnsignedIntInput } from './NumericFieldInput';

export interface HAProxyLimitsSectionProps {
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function HAProxyLimitsSection({ values, coreConfig, onChangeConfig }: HAProxyLimitsSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));
  const posErr = (key: string, val: number) =>
    coreConfig[key] !== undefined && val < 1 ? t('cores.haproxyForm.validationPositiveInt') : undefined;

  const maxconnErr = posErr('maxconn', values.maxconn);
  const connectErr = posErr('timeout_connect_ms', values.timeout_connect_ms);
  const clientErr = posErr('timeout_client_sec', values.timeout_client_sec);
  const serverErr = posErr('timeout_server_sec', values.timeout_server_sec);
  const tunnelErr = posErr('timeout_tunnel_sec', values.timeout_tunnel_sec);

  return (
    <section id="sec-limits" className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.haproxyForm.limitsTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.haproxyForm.limitsSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-3.5">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
          <FormField id="core-ha-maxconn" label={t('cores.haproxyForm.maxconn')} error={maxconnErr}>
            <UnsignedIntInput
              id="core-ha-maxconn"
              allowClearToDefault
              maxLength={7}
              placeholder="4096"
              hasError={Boolean(maxconnErr)}
              value={String(values.maxconn)}
              onValueChange={(digits) => update('maxconn', parseOptionalUnsignedInt(digits))}
            />
          </FormField>
          <FormField
            id="core-ha-timeout-connect"
            label={t('cores.haproxyForm.timeoutConnectMs')}
            error={connectErr}
          >
            <UnsignedIntInput
              id="core-ha-timeout-connect"
              allowClearToDefault
              maxLength={7}
              placeholder="5000"
              hasError={Boolean(connectErr)}
              value={String(values.timeout_connect_ms)}
              onValueChange={(digits) => update('timeout_connect_ms', parseOptionalUnsignedInt(digits))}
            />
          </FormField>
          <FormField
            id="core-ha-timeout-client"
            label={t('cores.haproxyForm.timeoutClientSec')}
            error={clientErr}
          >
            <UnsignedIntInput
              id="core-ha-timeout-client"
              allowClearToDefault
              maxLength={7}
              placeholder="300"
              hasError={Boolean(clientErr)}
              value={String(values.timeout_client_sec)}
              onValueChange={(digits) => update('timeout_client_sec', parseOptionalUnsignedInt(digits))}
            />
          </FormField>
        </div>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <FormField
            id="core-ha-timeout-server"
            label={t('cores.haproxyForm.timeoutServerSec')}
            error={serverErr}
          >
            <UnsignedIntInput
              id="core-ha-timeout-server"
              allowClearToDefault
              maxLength={7}
              placeholder="300"
              hasError={Boolean(serverErr)}
              value={String(values.timeout_server_sec)}
              onValueChange={(digits) => update('timeout_server_sec', parseOptionalUnsignedInt(digits))}
            />
          </FormField>
          <FormField
            id="core-ha-timeout-tunnel"
            label={t('cores.haproxyForm.timeoutTunnelSec')}
            error={tunnelErr}
          >
            <UnsignedIntInput
              id="core-ha-timeout-tunnel"
              allowClearToDefault
              maxLength={7}
              placeholder="3600"
              hasError={Boolean(tunnelErr)}
              value={String(values.timeout_tunnel_sec)}
              onValueChange={(digits) => update('timeout_tunnel_sec', parseOptionalUnsignedInt(digits))}
            />
          </FormField>
        </div>
      </div>
    </section>
  );
}
