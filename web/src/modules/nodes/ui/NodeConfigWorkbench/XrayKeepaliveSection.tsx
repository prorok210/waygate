import { useState } from 'react';
import { parseOptionalUnsignedInt } from '@/common/numericInput';
import { FormField, Switch } from '@/common/ui';
import { useI18n } from '@/i18n';
import { setNestedConfigField, type XrayResolvedConfig } from '../../model/nodeCoreModel';
import { formatKeepAliveError, formatXMuxRangeError } from '../../model/nodeNumericValidation';
import { RangeTextInput, UnsignedIntInput } from './NumericFieldInput';

export interface XrayKeepaliveSectionProps {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function XrayKeepaliveSection({ values, coreConfig, onChangeConfig }: XrayKeepaliveSectionProps) {
  const { t } = useI18n();
  const [focusedRange, setFocusedRange] = useState<'concurrency' | 'connections' | null>(null);

  const keepAliveErr = formatKeepAliveError(values.xmux_h_keep_alive_period, t);
  const concurrencyErr = formatXMuxRangeError(values.xmux_max_concurrency, t, focusedRange === 'concurrency');
  const connectionsErr = formatXMuxRangeError(values.xmux_max_connections, t, focusedRange === 'connections');
  const tcpKeepAliveErr = formatKeepAliveError(values.sockopt_tcp_keep_alive_interval, t);

  return (
    <section className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.xrayForm.keepaliveTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.xrayForm.keepaliveSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-4">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
          <FormField
            id="core-xray-xmux-keepalive"
            label={t('cores.xrayForm.xmuxKeepAlivePeriod')}
            error={keepAliveErr}
          >
            <UnsignedIntInput
              id="core-xray-xmux-keepalive"
              maxLength={6}
              hasError={Boolean(keepAliveErr)}
              placeholder="30"
              value={values.xmux_h_keep_alive_period}
              onValueChange={(digits) =>
                onChangeConfig(
                  setNestedConfigField(
                    coreConfig,
                    'xmux',
                    'h_keep_alive_period',
                    parseOptionalUnsignedInt(digits),
                  ),
                )
              }
            />
          </FormField>

          <FormField
            id="core-xray-xmux-concurrency"
            label={t('cores.xrayForm.xmuxMaxConcurrency')}
            error={concurrencyErr}
          >
            <RangeTextInput
              id="core-xray-xmux-concurrency"
              maxLength={15}
              hasError={Boolean(concurrencyErr)}
              placeholder="16-32"
              value={values.xmux_max_concurrency}
              onFocus={() => setFocusedRange('concurrency')}
              onBlur={() => setFocusedRange((prev) => (prev === 'concurrency' ? null : prev))}
              onValueChange={(range) =>
                onChangeConfig(setNestedConfigField(coreConfig, 'xmux', 'max_concurrency', range))
              }
            />
          </FormField>

          <FormField
            id="core-xray-xmux-connections"
            label={t('cores.xrayForm.xmuxMaxConnections')}
            error={connectionsErr}
          >
            <RangeTextInput
              id="core-xray-xmux-connections"
              maxLength={15}
              hasError={Boolean(connectionsErr)}
              placeholder={t('cores.xrayForm.xmuxConnectionsPlaceholder')}
              value={values.xmux_max_connections}
              onFocus={() => setFocusedRange('connections')}
              onBlur={() => setFocusedRange((prev) => (prev === 'connections' ? null : prev))}
              onValueChange={(range) =>
                onChangeConfig(setNestedConfigField(coreConfig, 'xmux', 'max_connections', range))
              }
            />
          </FormField>

          <FormField
            id="core-xray-sockopt-keepalive"
            label={t('cores.xrayForm.sockoptKeepAliveInterval')}
            error={tcpKeepAliveErr}
          >
            <UnsignedIntInput
              id="core-xray-sockopt-keepalive"
              maxLength={6}
              hasError={Boolean(tcpKeepAliveErr)}
              placeholder="30"
              value={values.sockopt_tcp_keep_alive_interval}
              onValueChange={(digits) =>
                onChangeConfig(
                  setNestedConfigField(
                    coreConfig,
                    'sockopt',
                    'tcp_keep_alive_interval',
                    parseOptionalUnsignedInt(digits),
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
        </div>
      </div>
    </section>
  );
}
