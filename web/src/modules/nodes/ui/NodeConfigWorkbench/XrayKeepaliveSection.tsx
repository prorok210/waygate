import { FormField, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { parseOptionalInt, setNestedConfigField, type XrayResolvedConfig } from '../../model/nodeCoreModel';

export interface XrayKeepaliveSectionProps {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XrayKeepaliveSection({ values, coreConfig, onChangeConfig }: XrayKeepaliveSectionProps) {
  const { t } = useI18n();

  return (
    <section className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.xrayForm.keepaliveTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.xrayForm.keepaliveSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-4">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
          <FormField id="core-xray-xmux-keepalive" label={t('cores.xrayForm.xmuxKeepAlivePeriod')}>
            <TextInput
              id="core-xray-xmux-keepalive"
              type="text"
              inputMode="numeric"
              monospace
              placeholder="30"
              value={values.xmux_h_keep_alive_period}
              onChange={(e) =>
                onChangeConfig(
                  setNestedConfigField(
                    coreConfig,
                    'xmux',
                    'h_keep_alive_period',
                    parseOptionalInt(e.target.value),
                  ),
                )
              }
            />
          </FormField>

          <FormField id="core-xray-xmux-concurrency" label={t('cores.xrayForm.xmuxMaxConcurrency')}>
            <TextInput
              id="core-xray-xmux-concurrency"
              monospace
              placeholder="16-32"
              value={values.xmux_max_concurrency}
              onChange={(e) =>
                onChangeConfig(setNestedConfigField(coreConfig, 'xmux', 'max_concurrency', e.target.value))
              }
            />
          </FormField>

          <FormField id="core-xray-xmux-connections" label={t('cores.xrayForm.xmuxMaxConnections')}>
            <TextInput
              id="core-xray-xmux-connections"
              monospace
              placeholder="0"
              value={values.xmux_max_connections}
              onChange={(e) =>
                onChangeConfig(setNestedConfigField(coreConfig, 'xmux', 'max_connections', e.target.value))
              }
            />
          </FormField>

          <FormField id="core-xray-sockopt-keepalive" label={t('cores.xrayForm.sockoptKeepAliveInterval')}>
            <TextInput
              id="core-xray-sockopt-keepalive"
              type="text"
              inputMode="numeric"
              monospace
              placeholder="30"
              value={values.sockopt_tcp_keep_alive_interval}
              onChange={(e) =>
                onChangeConfig(
                  setNestedConfigField(
                    coreConfig,
                    'sockopt',
                    'tcp_keep_alive_interval',
                    parseOptionalInt(e.target.value),
                  ),
                )
              }
            />
          </FormField>
        </div>

        <div className="flex flex-wrap items-center gap-6">
          <div className="flex items-center gap-2.5">
            <Switch
              id="core-xray-sockopt-tfo"
              aria-label={t('cores.xrayForm.sockoptTcpFastOpen')}
              checked={values.sockopt_tcp_fast_open}
              onCheckedChange={(checked) =>
                onChangeConfig(setNestedConfigField(coreConfig, 'sockopt', 'tcp_fast_open', checked))
              }
            />
            <label htmlFor="core-xray-sockopt-tfo" className="cursor-pointer text-[0.8125rem] text-fg">
              {t('cores.xrayForm.sockoptTcpFastOpen')}
            </label>
          </div>

          <div className="flex items-center gap-2.5">
            <Switch
              id="core-xray-sockopt-proxy"
              aria-label={t('cores.xrayForm.sockoptAcceptProxyProtocol')}
              checked={values.sockopt_accept_proxy_protocol}
              onCheckedChange={(checked) =>
                onChangeConfig(setNestedConfigField(coreConfig, 'sockopt', 'accept_proxy_protocol', checked))
              }
            />
            <label htmlFor="core-xray-sockopt-proxy" className="cursor-pointer text-[0.8125rem] text-fg">
              {t('cores.xrayForm.sockoptAcceptProxyProtocol')}
            </label>
          </div>
        </div>
      </div>
    </section>
  );
}
