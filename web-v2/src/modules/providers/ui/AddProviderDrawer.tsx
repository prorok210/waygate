import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { ProviderCategory } from '@/api/types';
import {
  Button,
  Dialog,
  FormField,
  InlineAlertBanner,
  Select,
  StatusBadge,
  TextInput,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersQueries } from '../api/providers.queries';
import { useCreateProviderMutation } from '../hooks/useProviderMutations';
import { buildInitialFieldValues } from '../model/providerHelpers';
import { ProviderFieldInput } from './ProviderFieldInput';

export interface AddProviderDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function AddProviderDrawerBody({ onOpenChange }: { onOpenChange: (open: boolean) => void }) {
  const { t } = useI18n();
  const { toast } = useToast();

  const [categoryFilter, setCategoryFilter] = useState<'all' | ProviderCategory>('all');
  const [selectedKind, setSelectedKind] = useState<string>('');
  const [name, setName] = useState('');
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);

  const catalogQuery = useQuery(providersQueries.catalog());

  const descriptors = useMemo(() => {
    const items = catalogQuery.data?.items ?? [];
    if (categoryFilter === 'all') return items;
    return items.filter((d) => d.category === categoryFilter);
  }, [catalogQuery.data, categoryFilter]);

  const activeDescriptor = useMemo(
    () => descriptors.find((d) => d.kind === selectedKind) ?? descriptors[0],
    [descriptors, selectedKind],
  );

  const effectiveConfigValues = useMemo(
    () => ({
      ...buildInitialFieldValues(activeDescriptor),
      ...configValues,
    }),
    [activeDescriptor, configValues],
  );

  const createMutation = useCreateProviderMutation({
    onSuccess: (created) => {
      toast({
        severity: 'success',
        title: t('providers.toastCreated', { name: created.name }),
        description: t('providers.toastCreatedDesc', {
          kind: created.kind,
          count: created.configured_keys.length,
        }),
      });
      onOpenChange(false);
    },
    onError: (msg) => {
      setFormError(msg);
    },
  });

  const handleSubmit = () => {
    if (!name.trim()) {
      setFormError(t('providers.errNameRequired'));
      return;
    }
    if (!activeDescriptor) {
      setFormError(t('providers.errKindRequired'));
      return;
    }
    for (const field of activeDescriptor.fields) {
      if (field.required && !(effectiveConfigValues[field.key] ?? '').trim()) {
        setFormError(t('providers.errFieldRequired', { label: field.label }));
        return;
      }
    }
    setFormError(null);
    const trimmedConfig: Record<string, string> = {};
    for (const field of activeDescriptor.fields) {
      const val = (effectiveConfigValues[field.key] ?? '').trim();
      if (val) trimmedConfig[field.key] = val;
    }
    createMutation.mutate({
      name: name.trim(),
      kind: activeDescriptor.kind,
      config: trimmedConfig,
    });
  };

  const isDirty = Boolean(name.trim() || Object.values(configValues).some((v) => v.trim().length > 0));

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      size="md"
      title={t('providers.addDrawerTitle')}
      description={t('providers.addDrawerSubtitle')}
      dirty={isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.close')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" size="md" onClick={requestClose}>
            {t('common.cancel')}
          </Button>
          <Button variant="primary" size="md" loading={createMutation.isPending} onClick={handleSubmit}>
            {t('providers.createSubmit')}
          </Button>
        </>
      )}
    >
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          handleSubmit();
        }}
      >
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField id="add-prov-category" label={t('providers.fieldCategory')}>
            <Select
              id="add-prov-category"
              value={categoryFilter}
              onChange={(e) => {
                setCategoryFilter(e.target.value as 'all' | ProviderCategory);
                setSelectedKind('');
                setConfigValues({});
              }}
            >
              <option value="all">{t('providers.categoryAllOption')}</option>
              <option value="vm">{t('providers.categoryVmOption')}</option>
              <option value="dns">{t('providers.categoryDnsOption')}</option>
            </Select>
          </FormField>

          <FormField id="add-prov-kind" label={t('providers.fieldProviderType')} required>
            <Select
              id="add-prov-kind"
              value={activeDescriptor?.kind ?? ''}
              onChange={(e) => {
                setSelectedKind(e.target.value);
                setConfigValues({});
              }}
            >
              {descriptors.map((d) => (
                <option key={d.kind} value={d.kind}>
                  {d.display_name} ({d.kind})
                </option>
              ))}
            </Select>
          </FormField>
        </div>

        <FormField id="add-prov-name" label={t('providers.fieldInstanceName')} required>
          <TextInput
            id="add-prov-name"
            monospace
            placeholder={activeDescriptor ? `${activeDescriptor.kind}-main` : 'hetzner-main'}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </FormField>

        {activeDescriptor ? (
          <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-table text-fg">{activeDescriptor.display_name}</span>
              <StatusBadge
                tone={activeDescriptor.source === 'plugin' ? 'violet' : 'info'}
                label={
                  activeDescriptor.source === 'plugin'
                    ? t('providers.sourcePlugin')
                    : t('providers.sourceBuiltin')
                }
                size="sm"
              />
            </div>
            <p className="type-meta text-fg-secondary">{activeDescriptor.description}</p>
            <div className="flex flex-wrap gap-1.5">
              {activeDescriptor.capabilities.can_allocate_ip ? (
                <StatusBadge tone="teal" label={t('providers.capAllocateIp')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_rotate_ip ? (
                <StatusBadge tone="teal" label={t('providers.capRotateIp')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_reboot_server ? (
                <StatusBadge tone="violet" label={t('providers.capRebootVm')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_manage_dns ? (
                <StatusBadge tone="ok" label={t('providers.capManageDns')} size="sm" />
              ) : null}
              {activeDescriptor.capabilities.requires_manual_ip ? (
                <StatusBadge tone="muted" label={t('providers.capManualIp')} size="sm" />
              ) : null}
            </div>
          </div>
        ) : null}

        {activeDescriptor && activeDescriptor.fields.length > 0 ? (
          <div className="flex flex-col gap-3">
            <span className="type-header text-fg-muted">{t('providers.credentialsSectionTitle')}</span>
            {activeDescriptor.fields.map((field) => (
              <ProviderFieldInput
                key={field.key}
                field={field}
                idPrefix="provider-field"
                value={effectiveConfigValues[field.key] ?? ''}
                onChange={(val) => setConfigValues((prev) => ({ ...prev, [field.key]: val }))}
              />
            ))}
          </div>
        ) : activeDescriptor ? (
          <p className="type-meta text-fg-muted">{t('providers.noCredentialsRequired')}</p>
        ) : null}
      </form>
    </Dialog>
  );
}

export function AddProviderDrawer({ open, onOpenChange }: AddProviderDrawerProps) {
  if (!open) return null;
  return <AddProviderDrawerBody onOpenChange={onOpenChange} />;
}
