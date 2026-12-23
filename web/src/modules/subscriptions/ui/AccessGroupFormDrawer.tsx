import { useState } from 'react';
import type { FormEvent } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Select, TextInput, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { bytesToGiBValue, gibToBytes } from '../model/formatters';

export interface AccessGroupFormDrawerProps {
  open: boolean;
  mode: 'create' | 'edit';
  group: Schemas['AccessGroupDTO'] | null;
  chains: readonly Schemas['ChainDTO'][];
  saving: boolean;
  onClose: () => void;
  onCreate: (body: Schemas['CreateAccessGroupRequest']) => Promise<unknown>;
  onUpdate: (id: number, body: Schemas['PatchAccessGroupRequest']) => Promise<unknown>;
}

function AccessGroupFormBody({
  mode,
  group,
  chains,
  saving,
  onClose,
  onCreate,
  onUpdate,
}: Omit<AccessGroupFormDrawerProps, 'open'>) {
  const { t } = useI18n();
  const [name, setName] = useState(group?.name ?? '');
  const [description, setDescription] = useState(group?.description ?? '');
  const [limitGiB, setLimitGiB] = useState(
    group && group.default_traffic_limit_bytes > 0
      ? String(Number(bytesToGiBValue(group.default_traffic_limit_bytes).toFixed(2)))
      : '0',
  );
  const [resetStrategy, setResetStrategy] = useState<Schemas['TrafficResetStrategy']>(
    group?.default_reset_strategy ?? 'none',
  );
  const [chainIds, setChainIds] = useState<number[]>(group ? [...group.chain_ids] : []);
  const [error, setError] = useState<string | null>(null);

  const toggleChain = (id: number) => {
    setChainIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  };

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    const trimmedName = name.trim();
    if (!trimmedName) {
      setError(t('subscriptions.accessGroups.validationNameRequired'));
      return;
    }
    const parsedLimit = Number(limitGiB.trim() === '' ? '0' : limitGiB);
    if (Number.isNaN(parsedLimit) || !Number.isFinite(parsedLimit) || parsedLimit < 0) {
      setError(t('subscriptions.accessGroups.validationLimitInvalid'));
      return;
    }
    setError(null);
    const limitBytes = parsedLimit > 0 ? gibToBytes(parsedLimit) : 0;
    const promise =
      mode === 'create'
        ? onCreate({
            name: trimmedName,
            description: description.trim(),
            default_traffic_limit_bytes: limitBytes,
            default_reset_strategy: resetStrategy,
            chain_ids: chainIds,
          })
        : onUpdate(group!.id, {
            name: trimmedName,
            description: description.trim(),
            default_traffic_limit_bytes: limitBytes,
            default_reset_strategy: resetStrategy,
            chain_ids: chainIds,
          });
    promise.catch((err: unknown) => {
      setError(err instanceof Error && err.message ? err.message : t('subscriptions.accessGroups.loadError'));
    });
  };

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      closeLabel={t('common.close')}
      title={
        mode === 'create'
          ? t('subscriptions.accessGroups.addGroup')
          : t('subscriptions.accessGroups.editGroup')
      }
      footer={() => (
        <>
          <Button variant="ghost" size="md" disabled={saving} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="access-group-form" variant="primary" size="md" loading={saving}>
            {mode === 'create' ? t('common.create') : t('common.save')}
          </Button>
        </>
      )}
    >
      <form id="access-group-form" onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        {error ? <InlineAlertBanner severity="error" message={error} /> : null}

        <FormField id="ag-name" label={t('subscriptions.accessGroups.nameLabel')} required>
          <TextInput
            id="ag-name"
            name="name"
            value={name}
            maxLength={64}
            spellCheck={false}
            placeholder={t('subscriptions.accessGroups.namePlaceholder')}
            onChange={(e) => setName(e.target.value)}
          />
        </FormField>

        <FormField
          id="ag-description"
          label={t('subscriptions.accessGroups.descriptionLabel')}
          optional
          optionalLabel={t('common.optional')}
        >
          <Textarea
            id="ag-description"
            name="description"
            rows={2}
            maxLength={512}
            value={description}
            placeholder={t('subscriptions.accessGroups.descriptionPlaceholder')}
            onChange={(e) => setDescription(e.target.value)}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField
            id="ag-default-limit"
            label={t('subscriptions.accessGroups.defaultLimitLabel')}
            helperText={t('subscriptions.accessGroups.defaultLimitHint')}
          >
            <TextInput
              id="ag-default-limit"
              name="default_traffic_limit_gb"
              type="number"
              min="0"
              step="0.5"
              inputMode="decimal"
              value={limitGiB}
              onChange={(e) => setLimitGiB(e.target.value)}
            />
          </FormField>

          <FormField id="ag-default-reset" label={t('subscriptions.accessGroups.defaultResetLabel')}>
            <Select
              id="ag-default-reset"
              name="default_reset_strategy"
              value={resetStrategy}
              onChange={(e) => setResetStrategy(e.target.value as Schemas['TrafficResetStrategy'])}
            >
              <option value="none">{t('subscriptions.resetScheduleOptions.none')}</option>
              <option value="day">{t('subscriptions.resetScheduleOptions.day')}</option>
              <option value="week">{t('subscriptions.resetScheduleOptions.week')}</option>
              <option value="month">{t('subscriptions.resetScheduleOptions.month')}</option>
            </Select>
          </FormField>
        </div>

        <fieldset className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3">
          <legend className="type-table px-1 text-fg">
            {t('subscriptions.accessGroups.chainsLegend', { count: chainIds.length })}
          </legend>
          {chains.length === 0 ? (
            <p className="type-meta text-fg-muted">{t('subscriptions.form.noChainsAvailable')}</p>
          ) : (
            <div className="flex max-h-44 flex-col gap-1.5 overflow-y-auto">
              {chains.map((chain) => (
                <label
                  key={chain.id}
                  className="waygate-touch-target flex min-h-10 cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 hover:bg-elevated"
                >
                  <input
                    type="checkbox"
                    checked={chainIds.includes(chain.id)}
                    onChange={() => toggleChain(chain.id)}
                    className="size-4 accent-accent"
                  />
                  <span translate="no" className="type-table truncate text-fg">
                    {chain.name}
                  </span>
                  {chain.label ? (
                    <span className="type-meta truncate text-fg-muted">· {chain.label}</span>
                  ) : null}
                </label>
              ))}
            </div>
          )}
        </fieldset>
      </form>
    </Dialog>
  );
}

export function AccessGroupFormDrawer(props: AccessGroupFormDrawerProps) {
  if (!props.open) return null;
  return <AccessGroupFormBody key={`${props.mode}-${props.group?.id ?? 'new'}`} {...props} />;
}
