import type { FormEvent } from 'react';
import { useMemo } from 'react';
import { Button, FormField, Select, TextInput } from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { useProbeSettings } from '../hooks/useProbeSettings';

export interface ProbeSettingsCardProps {
  onDirtyChange: (dirty: boolean) => void;
}

export function ProbeSettingsCard({ onDirtyChange }: ProbeSettingsCardProps) {
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const state = useProbeSettings(onDirtyChange);

  const nodeOptions = useMemo<SelectOption[]>(() => {
    const base: SelectOption[] = [
      { value: '0', label: t('settings.probe.nodeAuto') },
      ...state.nodes.map((node) => {
        const addr = node.public_ipv4 || node.agent_addr || node.tunnel?.remote_addr || '';
        return {
          value: String(node.id),
          label: addr ? `${node.name} (${addr})` : node.name,
        };
      }),
    ];
    if (state.form.nodeId !== '0' && !state.nodes.some((n) => String(n.id) === state.form.nodeId)) {
      base.push({
        value: state.form.nodeId,
        label: t('settings.probe.nodeUnavailable', { id: state.form.nodeId }),
      });
    }
    return base;
  }, [state.form.nodeId, state.nodes, t]);

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    if (!canMutate) return;
    state.submitProbeSettings();
  };

  return (
    <form id="probe-settings" onSubmit={handleSubmit} noValidate>
      <section className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6">
        <div className="flex flex-col gap-1 border-b border-line-divider pb-4">
          <h2 className="type-heading-display text-fg">{t('settings.probe.heading')}</h2>
          <p className="type-body text-fg-secondary">{t('settings.probe.description')}</p>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <FormField
            id="settings-probe-node-select"
            label={t('settings.probe.nodeLabel')}
            helperText={t('settings.probe.nodeHelper')}
          >
            <Select
              id="settings-probe-node-select"
              disabled={!canMutate}
              value={state.form.nodeId}
              options={nodeOptions}
              onValueChange={state.updateNodeId}
            />
          </FormField>

          <FormField
            id="settings-probe-url-input"
            label={t('settings.probe.urlLabel')}
            optional
            optionalLabel={t('common.optional')}
            error={state.urlError}
            helperText={t('settings.probe.urlHelper')}
          >
            <TextInput
              id="settings-probe-url-input"
              name="probe_url"
              type="url"
              spellCheck={false}
              disabled={!canMutate}
              value={state.form.probeUrl}
              onChange={(event) => state.updateProbeUrl(event.target.value)}
              placeholder={t('settings.probe.urlPlaceholder')}
              monospace
              hasError={Boolean(state.urlError)}
            />
          </FormField>
        </div>

        {canMutate ? (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line-divider pt-4">
            {state.isDirty ? (
              <Button variant="secondary" size="md" onClick={state.resetChanges}>
                {t('settings.discardChanges')}
              </Button>
            ) : null}
            <Button type="submit" variant="primary" size="md">
              {t('settings.probe.saveButton')}
            </Button>
          </div>
        ) : null}
      </section>
    </form>
  );
}
