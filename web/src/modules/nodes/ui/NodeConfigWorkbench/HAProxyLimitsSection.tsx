import { FormField, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  parseOptionalInt,
  updateTopConfigField,
  type HAProxyResolvedConfig,
} from '../../model/nodeCoreModel';

export interface HAProxyLimitsSectionProps {
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function HAProxyLimitsSection({ values, coreConfig, onChangeConfig }: HAProxyLimitsSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  return (
    <section id="sec-limits" className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.haproxyForm.limitsTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.haproxyForm.limitsSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-3.5">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
          <FormField id="core-ha-maxconn" label={t('cores.haproxyForm.maxconn')}>
            <TextInput
              id="core-ha-maxconn"
              type="text"
              inputMode="numeric"
              monospace
              value={String(values.maxconn)}
              onChange={(e) => update('maxconn', parseOptionalInt(e.target.value))}
            />
          </FormField>
          <FormField id="core-ha-timeout-connect" label={t('cores.haproxyForm.timeoutConnectMs')}>
            <TextInput
              id="core-ha-timeout-connect"
              type="text"
              inputMode="numeric"
              monospace
              value={String(values.timeout_connect_ms)}
              onChange={(e) => update('timeout_connect_ms', parseOptionalInt(e.target.value))}
            />
          </FormField>
          <FormField id="core-ha-timeout-client" label={t('cores.haproxyForm.timeoutClientSec')}>
            <TextInput
              id="core-ha-timeout-client"
              type="text"
              inputMode="numeric"
              monospace
              value={String(values.timeout_client_sec)}
              onChange={(e) => update('timeout_client_sec', parseOptionalInt(e.target.value))}
            />
          </FormField>
        </div>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <FormField id="core-ha-timeout-server" label={t('cores.haproxyForm.timeoutServerSec')}>
            <TextInput
              id="core-ha-timeout-server"
              type="text"
              inputMode="numeric"
              monospace
              value={String(values.timeout_server_sec)}
              onChange={(e) => update('timeout_server_sec', parseOptionalInt(e.target.value))}
            />
          </FormField>
          <FormField id="core-ha-timeout-tunnel" label={t('cores.haproxyForm.timeoutTunnelSec')}>
            <TextInput
              id="core-ha-timeout-tunnel"
              type="text"
              inputMode="numeric"
              monospace
              value={String(values.timeout_tunnel_sec)}
              onChange={(e) => update('timeout_tunnel_sec', parseOptionalInt(e.target.value))}
            />
          </FormField>
        </div>
      </div>
    </section>
  );
}
