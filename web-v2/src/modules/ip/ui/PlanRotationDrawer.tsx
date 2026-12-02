import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type {
  IPRotationDTO,
  NodeDTO,
  PlanRotationRequest,
  ProviderDTO,
  ProviderDescriptorDTO,
} from '@/api/types';
import { Button, Drawer, FormField, InlineAlertBanner, Select, TextInput, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ipApi, ipKeys } from '../api/ip.queries';
import { extractIpApiError } from '../model/ipUtils';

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

function PlanRotationForm({
  nodes,
  providers,
  providerCatalog,
  initialNodeId,
  onClose,
  onPlanned,
}: PlanRotationFormProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [nodeId, setNodeId] = useState<string>(initialNodeId ? String(initialNodeId) : '');
  const [providerId, setProviderId] = useState<string>('');
  const [dnsProviderId, setDnsProviderId] = useState<string>('');
  const [domain, setDomain] = useState<string>('');

  const [allocateIpv4, setAllocateIpv4] = useState<boolean>(false);
  const [newIpv4, setNewIpv4] = useState<string>('');
  const [allocateIpv6, setAllocateIpv6] = useState<boolean>(false);
  const [newIpv6, setNewIpv6] = useState<string>('');
  const [validationError, setValidationError] = useState<string | null>(null);

  const descriptorByKind = new Map(providerCatalog.map((desc) => [desc.kind, desc]));
  const vmProviders = providers.filter((p) => p.category === 'vm');
  const dnsProviders = providers.filter(
    (p) => p.category === 'dns' && descriptorByKind.get(p.kind)?.capabilities.can_manage_dns !== false,
  );
  const selectedVmProvider = vmProviders.find((p) => String(p.id) === providerId) ?? null;
  const selectedVmCapabilities = selectedVmProvider
    ? descriptorByKind.get(selectedVmProvider.kind)?.capabilities
    : undefined;

  const isDirty =
    nodeId !== (initialNodeId ? String(initialNodeId) : '') ||
    providerId !== '' ||
    dnsProviderId !== '' ||
    domain.trim() !== '' ||
    allocateIpv4 ||
    allocateIpv6 ||
    newIpv4.trim() !== '' ||
    newIpv6.trim() !== '';

  const planMutation = useMutation({
    mutationFn: (payload: PlanRotationRequest) => ipApi.planRotation(payload),
    onSuccess: (created) => {
      void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
      toast({
        severity: 'success',
        title: t('ip.planDrawer.toastPlannedTitle', { id: created.id }),
        description: t('ip.planDrawer.toastPlannedDesc', {
          node: created.node_name || t('ip.checks.nodeFallback', { id: created.node_id }),
        }),
      });
      onPlanned?.(created);
      onClose();
    },
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setValidationError(null);

    const parsedNodeId = Number.parseInt(nodeId, 10);
    if (!Number.isFinite(parsedNodeId) || parsedNodeId <= 0) {
      setValidationError(t('ip.planDrawer.valNodeRequired'));
      return;
    }

    const trimmedIpv4 = allocateIpv4 ? '' : newIpv4.trim();
    const trimmedIpv6 = allocateIpv6 ? '' : newIpv6.trim();

    if (!allocateIpv4 && !allocateIpv6 && !trimmedIpv4 && !trimmedIpv6) {
      setValidationError(t('ip.planDrawer.valTargetRequired'));
      return;
    }

    if ((allocateIpv4 || allocateIpv6) && !providerId) {
      setValidationError(t('ip.planDrawer.valProviderRequired'));
      return;
    }

    if (
      (allocateIpv4 || allocateIpv6) &&
      selectedVmProvider &&
      selectedVmCapabilities &&
      !selectedVmCapabilities.can_allocate_ip
    ) {
      setValidationError(t('ip.planDrawer.valProviderUnsupported', { name: selectedVmProvider.name }));
      return;
    }

    const payload: PlanRotationRequest = { node_id: parsedNodeId };
    if (providerId) payload.provider_id = Number.parseInt(providerId, 10);
    if (dnsProviderId) payload.dns_provider_id = Number.parseInt(dnsProviderId, 10);
    if (domain.trim()) payload.domain = domain.trim();
    if (allocateIpv4) payload.allocate_ipv4 = true;
    else if (trimmedIpv4) payload.new_ipv4 = trimmedIpv4;
    if (allocateIpv6) payload.allocate_ipv6 = true;
    else if (trimmedIpv6) payload.new_ipv6 = trimmedIpv6;

    planMutation.mutate(payload);
  };

  const apiErr = planMutation.error ? extractIpApiError(planMutation.error) : null;

  return (
    <Drawer
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      side="right"
      width={480}
      title={t('ip.planDrawer.title')}
      subtitle={t('ip.planDrawer.subtitle')}
      closeLabel={t('ip.planDrawer.closeLabel')}
      dirty={isDirty && !planMutation.isPending}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" onClick={requestClose} disabled={planMutation.isPending}>
            {t('ip.planDrawer.cancel')}
          </Button>
          <Button type="submit" form="plan-rotation-form" variant="primary" loading={planMutation.isPending}>
            {t('ip.planDrawer.submit')}
          </Button>
        </>
      )}
    >
      <form id="plan-rotation-form" onSubmit={handleSubmit} className="flex flex-col gap-4">
        {validationError ? <InlineAlertBanner severity="error" message={validationError} /> : null}
        {apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={apiErr.code}
            message={apiErr.message}
            retryAfterSec={apiErr.retryAfterSec}
          />
        ) : null}

        <FormField id="plan-node-id" label={t('ip.planDrawer.nodeLabel')} required>
          <Select id="plan-node-id" name="node_id" value={nodeId} onChange={(e) => setNodeId(e.target.value)}>
            <option value="">{t('ip.planDrawer.nodePlaceholder')}</option>
            {nodes.map((node) => (
              <option key={node.id} value={String(node.id)}>
                {node.name} ({node.public_ipv4 || node.public_domain || node.agent_addr})
              </option>
            ))}
          </Select>
        </FormField>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <FormField
            id="plan-provider-id"
            label={t('ip.planDrawer.vmProviderLabel')}
            optional
            helperText={t('ip.planDrawer.vmProviderHelper')}
          >
            <Select
              id="plan-provider-id"
              name="provider_id"
              value={providerId}
              onChange={(e) => setProviderId(e.target.value)}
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

          <FormField id="plan-dns-provider-id" label={t('ip.planDrawer.dnsProviderLabel')} optional>
            <Select
              id="plan-dns-provider-id"
              name="dns_provider_id"
              value={dnsProviderId}
              onChange={(e) => setDnsProviderId(e.target.value)}
            >
              <option value="">{t('ip.planDrawer.dnsProviderNone')}</option>
              {dnsProviders.map((prov) => (
                <option key={prov.id} value={String(prov.id)}>
                  {prov.name} ({prov.kind})
                </option>
              ))}
            </Select>
          </FormField>
        </div>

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
            value={domain}
            onChange={(e) => setDomain(e.target.value)}
            placeholder="edge-eu.example.com…"
          />
        </FormField>

        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
          <span className="type-header text-fg-secondary">{t('ip.planDrawer.ipv4Heading')}</span>

          <label className="flex min-h-11 cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={allocateIpv4}
              onChange={(e) => {
                const checked = e.target.checked;
                setAllocateIpv4(checked);
                if (checked) setNewIpv4('');
              }}
              className="size-4 accent-accent"
            />
            <span className="type-table text-fg">{t('ip.planDrawer.allocateIpv4Label')}</span>
          </label>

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
              value={newIpv4}
              onChange={(e) => {
                setNewIpv4(e.target.value);
                if (e.target.value.trim()) setAllocateIpv4(false);
              }}
              placeholder="203.0.113.105…"
            />
          </FormField>
        </div>

        <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
          <span className="type-header text-fg-secondary">{t('ip.planDrawer.ipv6Heading')}</span>

          <label className="flex min-h-11 cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={allocateIpv6}
              onChange={(e) => {
                const checked = e.target.checked;
                setAllocateIpv6(checked);
                if (checked) setNewIpv6('');
              }}
              className="size-4 accent-accent"
            />
            <span className="type-table text-fg">{t('ip.planDrawer.allocateIpv6Label')}</span>
          </label>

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
              value={newIpv6}
              onChange={(e) => {
                setNewIpv6(e.target.value);
                if (e.target.value.trim()) setAllocateIpv6(false);
              }}
              placeholder="2001:db8:20::105…"
            />
          </FormField>
        </div>
      </form>
    </Drawer>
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
