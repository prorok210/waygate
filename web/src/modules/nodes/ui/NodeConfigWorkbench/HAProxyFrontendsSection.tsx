import { FormField, InlineAlertBanner, Switch, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  parseOptionalInt,
  updateTopConfigField,
  type HAProxyResolvedConfig,
} from '../../model/nodeCoreModel';

export interface HAProxyFrontendsSectionProps {
  values: HAProxyResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function HAProxyFrontendsSection({
  values,
  coreConfig,
  onChangeConfig,
}: HAProxyFrontendsSectionProps) {
  const { t } = useI18n();
  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  return (
    <section id="sec-frontends" className="flex flex-col gap-4 px-6 py-5">
      <div className="flex flex-col gap-0.5">
        <h3 className="type-heading text-fg">{t('cores.haproxyForm.frontendsTitle')}</h3>
        <p className="type-meta text-fg-secondary">{t('cores.haproxyForm.frontendsSubtitle')}</p>
      </div>

      <div className="flex min-w-0 flex-col gap-4">
        <div className="grid grid-cols-1 items-end gap-4 sm:grid-cols-2">
          <div className="flex flex-wrap items-center gap-6 pb-1.5">
            <div className="flex items-center gap-2.5">
              <Switch
                id="core-ha-bind-v4"
                aria-label={t('cores.haproxyForm.bindIpv4')}
                checked={values.bind_ipv4}
                onCheckedChange={(checked) => update('bind_ipv4', checked)}
              />
              <label htmlFor="core-ha-bind-v4" className="cursor-pointer text-[0.8125rem] text-fg">
                {t('cores.haproxyForm.bindIpv4')}
              </label>
            </div>
            <div className="flex items-center gap-2.5">
              <Switch
                id="core-ha-bind-v6"
                aria-label={t('cores.haproxyForm.bindIpv6')}
                checked={values.bind_ipv6}
                onCheckedChange={(checked) => update('bind_ipv6', checked)}
              />
              <label htmlFor="core-ha-bind-v6" className="cursor-pointer text-[0.8125rem] text-fg">
                {t('cores.haproxyForm.bindIpv6')}
              </label>
            </div>
          </div>

          <FormField id="core-ha-default-port" label={t('cores.haproxyForm.defaultListenPort')}>
            <TextInput
              id="core-ha-default-port"
              type="text"
              inputMode="numeric"
              monospace
              value={String(values.default_listen_port)}
              onChange={(e) => update('default_listen_port', parseOptionalInt(e.target.value))}
            />
          </FormField>
        </div>

        {!values.bind_ipv4 && !values.bind_ipv6 ? (
          <InlineAlertBanner severity="warning" message={t('cores.haproxyForm.bindAtLeastOneWarn')} />
        ) : null}
      </div>
    </section>
  );
}
