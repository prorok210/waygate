import { FormField, TextInput } from '@/common/ui';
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
    <section className="flex flex-col gap-3 rounded-md border border-line-divider bg-input/60 p-4">
      <div className="flex flex-col gap-0.5">
        <h4 className="type-header text-fg-secondary">{t('cores.xrayForm.keepaliveTitle')}</h4>
        <span className="type-meta text-fg-muted">{t('cores.xrayForm.keepaliveSubtitle')}</span>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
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
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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

        <div className="flex flex-wrap items-end gap-4 pb-2">
          <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
            <input
              id="core-xray-sockopt-tfo"
              type="checkbox"
              checked={values.sockopt_tcp_fast_open}
              onChange={(e) =>
                onChangeConfig(setNestedConfigField(coreConfig, 'sockopt', 'tcp_fast_open', e.target.checked))
              }
              className="size-4 accent-accent"
            />
            <span>{t('cores.xrayForm.sockoptTcpFastOpen')}</span>
          </label>

          <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
            <input
              id="core-xray-sockopt-proxy"
              type="checkbox"
              checked={values.sockopt_accept_proxy_protocol}
              onChange={(e) =>
                onChangeConfig(
                  setNestedConfigField(coreConfig, 'sockopt', 'accept_proxy_protocol', e.target.checked),
                )
              }
              className="size-4 accent-accent"
            />
            <span>{t('cores.xrayForm.sockoptAcceptProxyProtocol')}</span>
          </label>
        </div>
      </div>
    </section>
  );
}
