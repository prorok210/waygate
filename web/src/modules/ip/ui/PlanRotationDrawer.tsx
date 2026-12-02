import type { IPRotationDTO, NodeDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { usePlanRotationForm } from '../hooks/usePlanRotationForm';

export interface PlanRotationDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodes: readonly NodeDTO[];
  providers: readonly ProviderDTO[];
  providerCatalog: readonly ProviderDescriptorDTO[];
  initialNodeId?: number | null;
  onPlanned?: (rotation: IPRotationDTO) => void;
}

export type PlanRotationModalProps = PlanRotationDrawerProps;

interface PlanRotationFormProps {
  nodes: readonly NodeDTO[];
  providers: readonly ProviderDTO[];
  providerCatalog: readonly ProviderDescriptorDTO[];
  initialNodeId: number | null;
  onClose: () => void;
  onPlanned?: (rotation: IPRotationDTO) => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function PlanRotationForm({
  nodes,
  providers,
  providerCatalog,
  initialNodeId,
  onClose,
  onPlanned,
}: PlanRotationFormProps) {
  const { t } = useI18n();
  const {
    form,
    descriptorByKind,
    vmProviders,
    dnsProviders,
    allocateIpv4,
    allocateIpv6,
    setAllocateIpv4,
    setNewIpv4,
    setAllocateIpv6,
    setNewIpv6,
    isDirty,
    isPending,
    validationError,
    apiErr,
    handleSubmit,
  } = usePlanRotationForm({
    providers,
    providerCatalog,
    initialNodeId,
    onClose,
    onPlanned,
  });

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="lg"
      title={t('ip.planDrawer.title')}
      description={t('ip.planDrawer.subtitle')}
      closeLabel={t('ip.planDrawer.closeLabel')}
      dirty={isDirty && !isPending}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" onClick={requestClose} disabled={isPending}>
            {t('ip.planDrawer.cancel')}
          </Button>
          <Button type="submit" form="plan-rotation-form" variant="primary" loading={isPending}>
            {t('ip.planDrawer.submit')}
          </Button>
        </>
      )}
    >
      <form id="plan-rotation-form" noValidate onSubmit={handleSubmit} className="flex flex-col gap-4">
        {validationError ? <InlineAlertBanner severity="error" message={validationError} /> : null}
        {apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={apiErr.code}
            message={apiErr.message}
            retryAfterSec={apiErr.retryAfterSec}
          />
        ) : null}

        <form.Field name="nodeId">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField id="plan-node-id" label={t('ip.planDrawer.nodeLabel')} required error={error}>
                <Select
                  id="plan-node-id"
                  name="node_id"
                  value={field.state.value}
                  hasError={Boolean(error)}
                  onChange={(e) => {
                    field.handleChange(e.target.value);
                    if (field.state.meta.errorMap.onSubmit) {
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: { ...prev.errorMap, onSubmit: undefined },
                      }));
                    }
                  }}
                >
                  <option value="">{t('ip.planDrawer.nodePlaceholder')}</option>
                  {nodes.map((node) => (
                    <option key={node.id} value={String(node.id)}>
                      {node.name} ({node.public_ipv4 || node.public_domain || node.agent_addr})
                    </option>
                  ))}
                </Select>
              </FormField>
            );
          }}
        </form.Field>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <form.Field name="providerId">
            {(field) => {
              const error = firstErrorString(field.state.meta.errors);
              return (
                <FormField
                  id="plan-provider-id"
                  label={t('ip.planDrawer.vmProviderLabel')}
                  optional
                  helperText={t('ip.planDrawer.vmProviderHelper')}
                  error={error}
                >
                  <Select
                    id="plan-provider-id"
                    name="provider_id"
                    value={field.state.value}
                    hasError={Boolean(error)}
                    onChange={(e) => {
                      field.handleChange(e.target.value);
                      if (field.state.meta.errorMap.onSubmit) {
                        field.setMeta((prev) => ({
                          ...prev,
                          errorMap: { ...prev.errorMap, onSubmit: undefined },
                        }));
                      }
                    }}
                  >
                    <option value="">{t('ip.planDrawer.vmProviderNone')}</option>
                    {vmProviders.map((prov) => {
                      const canAllocate = descriptorByKind.get(prov.kind)?.capabilities.can_allocate_ip;
                      return (
                        <option key={prov.id} value={String(prov.id)}>
                          {prov.name} ({prov.kind}
                          {canAllocate ? t('ip.planDrawer.canAllocateTag') : ''})
                        </option>
                      );
                    })}
                  </Select>
                </FormField>
              );
            }}
          </form.Field>

          <form.Field name="dnsProviderId">
            {(field) => (
              <FormField id="plan-dns-provider-id" label={t('ip.planDrawer.dnsProviderLabel')} optional>
                <Select
                  id="plan-dns-provider-id"
                  name="dns_provider_id"
                  value={field.state.value}
                  onChange={(e) => field.handleChange(e.target.value)}
                >
                  <option value="">{t('ip.planDrawer.dnsProviderNone')}</option>
                  {dnsProviders.map((prov) => (
                    <option key={prov.id} value={String(prov.id)}>
                      {prov.name} ({prov.kind})
                    </option>
                  ))}
                </Select>
              </FormField>
            )}
          </form.Field>
        </div>

        <form.Field name="domain">
          {(field) => (
            <FormField
              id="plan-domain"
              label={t('ip.planDrawer.domainLabel')}
              optional
              helperText={t('ip.planDrawer.domainHelper')}
            >
              <TextInput
                id="plan-domain"
                name="domain"
                type="text"
                monospace
                spellCheck={false}
                autoComplete="off"
                value={field.state.value}
                onChange={(e) => field.handleChange(e.target.value)}
                placeholder="edge-eu.example.com…"
              />
            </FormField>
          )}
        </form.Field>

        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
          <span className="type-header text-fg-secondary">{t('ip.planDrawer.ipv4Heading')}</span>

          <label className="flex min-h-11 cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={allocateIpv4}
              onChange={(e) => setAllocateIpv4(e.target.checked)}
              className="size-4 accent-accent"
            />
            <span className="type-table text-fg">{t('ip.planDrawer.allocateIpv4Label')}</span>
          </label>

          <form.Field name="newIpv4">
            {(field) => (
              <FormField
                id="plan-new-ipv4"
                label={t('ip.planDrawer.manualIpv4Label')}
                optional
                helperText={
                  allocateIpv4 ? t('ip.planDrawer.manualIpv4Disabled') : t('ip.planDrawer.manualIpv4Helper')
                }
              >
                <TextInput
                  id="plan-new-ipv4"
                  name="new_ipv4"
                  type="text"
                  monospace
                  spellCheck={false}
                  autoComplete="off"
                  disabled={allocateIpv4}
                  value={field.state.value}
                  onChange={(e) => setNewIpv4(e.target.value)}
                  placeholder="203.0.113.105…"
                />
              </FormField>
            )}
          </form.Field>
        </div>

        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
          <span className="type-header text-fg-secondary">{t('ip.planDrawer.ipv6Heading')}</span>

          <label className="flex min-h-11 cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={allocateIpv6}
              onChange={(e) => setAllocateIpv6(e.target.checked)}
              className="size-4 accent-accent"
            />
            <span className="type-table text-fg">{t('ip.planDrawer.allocateIpv6Label')}</span>
          </label>

          <form.Field name="newIpv6">
            {(field) => (
              <FormField
                id="plan-new-ipv6"
                label={t('ip.planDrawer.manualIpv6Label')}
                optional
                helperText={
                  allocateIpv6 ? t('ip.planDrawer.manualIpv6Disabled') : t('ip.planDrawer.manualIpv6Helper')
                }
              >
                <TextInput
                  id="plan-new-ipv6"
                  name="new_ipv6"
                  type="text"
                  monospace
                  spellCheck={false}
                  autoComplete="off"
                  disabled={allocateIpv6}
                  value={field.state.value}
                  onChange={(e) => setNewIpv6(e.target.value)}
                  placeholder="2001:db8:20::105…"
                />
              </FormField>
            )}
          </form.Field>
        </div>
      </form>
    </Dialog>
  );
}

export function PlanRotationDrawer({
  open,
  onOpenChange,
  nodes,
  providers,
  providerCatalog,
  initialNodeId = null,
  onPlanned,
}: PlanRotationDrawerProps) {
  if (!open) return null;
  return (
    <PlanRotationForm
      nodes={nodes}
      providers={providers}
      providerCatalog={providerCatalog}
      initialNodeId={initialNodeId}
      onClose={() => onOpenChange(false)}
      onPlanned={onPlanned}
    />
  );
}

export const PlanRotationModal = PlanRotationDrawer;
