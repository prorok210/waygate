import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { providersApi, queryKeys } from '../../api/queries';
import type { ProviderCategory, ProviderDescriptorDTO, ProviderFieldDTO } from '../../api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  SecretInput,
  Select,
  SlideOverInspector,
  StatusBadge,
  TextInput,
  useToast,
} from '../../components/ui';

export interface AddProviderDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function buildInitialFieldValues(descriptor: ProviderDescriptorDTO | undefined): Record<string, string> {
  const out: Record<string, string> = {};
  if (!descriptor) return out;
  for (const field of descriptor.fields) {
    if (field.type === 'select' && field.options && field.options.length > 0) {
      out[field.key] = field.options[0]!;
    } else {
      out[field.key] = '';
    }
  }
  return out;
}

function AddProviderDrawerBody({ onOpenChange }: { onOpenChange: (open: boolean) => void }) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [categoryFilter, setCategoryFilter] = useState<'all' | ProviderCategory>('all');
  const [selectedKind, setSelectedKind] = useState<string>('');
  const [name, setName] = useState('');
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);

  const catalogQuery = useQuery({
    queryKey: queryKeys.providers.catalog(),
    queryFn: () => providersApi.catalog(),
  });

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

  const createMutation = useMutation({
    mutationFn: () => {
      if (!activeDescriptor) throw new Error('Select a provider kind.');
      const trimmedConfig: Record<string, string> = {};
      for (const field of activeDescriptor.fields) {
        const val = (effectiveConfigValues[field.key] ?? '').trim();
        if (val) {
          trimmedConfig[field.key] = val;
        }
      }
      return providersApi.create({
        name: name.trim(),
        kind: activeDescriptor.kind,
        config: trimmedConfig,
      });
    },
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.providers.list() });
      toast({
        severity: 'success',
        title: `Provider ${created.name} created`,
        description: `${created.kind} · ${created.configured_keys.length} keys stored encrypted at rest.`,
      });
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setFormError(`${err.code} (${err.status}): ${err.error}`);
      } else {
        setFormError(err instanceof Error ? err.message : 'Failed to create provider.');
      }
    },
  });

  const handleSubmit = () => {
    if (!name.trim()) {
      setFormError('Provider name is required.');
      return;
    }
    if (!activeDescriptor) {
      setFormError('Provider kind is required.');
      return;
    }
    for (const field of activeDescriptor.fields) {
      if (field.required && !(effectiveConfigValues[field.key] ?? '').trim()) {
        setFormError(`${field.label} is required.`);
        return;
      }
    }
    setFormError(null);
    createMutation.mutate();
  };

  const renderField = (field: ProviderFieldDTO) => {
    const id = `provider-field-${field.key}`;
    const val = effectiveConfigValues[field.key] ?? '';

    if (field.type === 'select' && field.options) {
      return (
        <FormField key={field.key} id={id} label={field.label} required={field.required}>
          <Select
            id={id}
            value={val}
            onChange={(e) => setConfigValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
          >
            {field.options.map((opt) => (
              <option key={opt} value={opt}>
                {opt}
              </option>
            ))}
          </Select>
        </FormField>
      );
    }

    if (field.type === 'password' || field.secret) {
      return (
        <FormField key={field.key} id={id} label={field.label} required={field.required}>
          <SecretInput
            id={id}
            placeholder={field.placeholder}
            value={val}
            onChange={(e) => setConfigValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
          />
        </FormField>
      );
    }

    return (
      <FormField key={field.key} id={id} label={field.label} required={field.required}>
        <TextInput
          id={id}
          monospace
          placeholder={field.placeholder}
          value={val}
          onChange={(e) => setConfigValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
        />
      </FormField>
    );
  };

  const isDirty = Boolean(name.trim() || Object.values(configValues).some((v) => v.trim().length > 0));

  return (
    <SlideOverInspector
      open
      onOpenChange={onOpenChange}
      width={480}
      title="Add Cloud / DNS Provider"
      subtitle="Credentials are encrypted at rest and never returned by the API"
      dirty={isDirty}
      footer={
        <>
          <Button variant="secondary" size="md" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="primary" size="md" loading={createMutation.isPending} onClick={handleSubmit}>
            Create Provider
          </Button>
        </>
      }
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
          <FormField id="add-prov-category" label="Category">
            <Select
              id="add-prov-category"
              value={categoryFilter}
              onChange={(e) => {
                setCategoryFilter(e.target.value as 'all' | ProviderCategory);
                setSelectedKind('');
                setConfigValues({});
              }}
            >
              <option value="all">All Categories</option>
              <option value="vm">VM / IP Providers</option>
              <option value="dns">DNS Providers</option>
            </Select>
          </FormField>

          <FormField id="add-prov-kind" label="Provider Type" required>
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

        <FormField id="add-prov-name" label="Provider Instance Name" required>
          <TextInput
            id="add-prov-name"
            monospace
            placeholder={activeDescriptor ? `${activeDescriptor.kind}-main` : 'hetzner-main'}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </FormField>

        {activeDescriptor ? (
          <div className="flex flex-col gap-3 rounded-[12px] border border-white/8 bg-[#111118] p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-table text-[#F8FAFC]">{activeDescriptor.display_name}</span>
              <StatusBadge
                tone={activeDescriptor.source === 'plugin' ? 'violet' : 'info'}
                label={activeDescriptor.source === 'plugin' ? 'Plugin' : 'Built-in'}
                size="sm"
              />
            </div>
            <p className="type-meta text-[#A0A4B8]">{activeDescriptor.description}</p>
            <div className="flex flex-wrap gap-1.5">
              {activeDescriptor.capabilities.can_allocate_ip ? (
                <StatusBadge tone="teal" label="Allocate IP" size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_rotate_ip ? (
                <StatusBadge tone="teal" label="Rotate IP" size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_reboot_server ? (
                <StatusBadge tone="violet" label="Reboot VM" size="sm" />
              ) : null}
              {activeDescriptor.capabilities.can_manage_dns ? (
                <StatusBadge tone="ok" label="Manage DNS" size="sm" />
              ) : null}
              {activeDescriptor.capabilities.requires_manual_ip ? (
                <StatusBadge tone="muted" label="Manual IP Input" size="sm" />
              ) : null}
            </div>
          </div>
        ) : null}

        {activeDescriptor && activeDescriptor.fields.length > 0 ? (
          <div className="flex flex-col gap-3">
            <span className="type-header text-[#8B8FA3]">Provider Credentials &amp; Options</span>
            {activeDescriptor.fields.map(renderField)}
          </div>
        ) : activeDescriptor ? (
          <p className="type-meta text-[#8B8FA3]">
            This provider type requires no credentials at the provider level.
          </p>
        ) : null}
      </form>
    </SlideOverInspector>
  );
}

export function AddProviderDrawer({ open, onOpenChange }: AddProviderDrawerProps) {
  if (!open) return null;
  return <AddProviderDrawerBody onOpenChange={onOpenChange} />;
}
