import { useState } from 'react';
import type { FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ipApi, providersApi, queryKeys } from '../../api/queries';
import type { IPRotationDTO, NodeDTO, PlanRotationRequest } from '../../api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  Select,
  SlideOverInspector,
  TextInput,
  useToast,
} from '../../components/ui';
import { extractApiError } from './ipUtils';

export interface PlanRotationModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodes: readonly NodeDTO[];
  initialNodeId?: number | null;
  onPlanned?: (rotation: IPRotationDTO) => void;
}

interface PlanRotationFormProps {
  nodes: readonly NodeDTO[];
  initialNodeId: number | null;
  onClose: () => void;
  onPlanned?: (rotation: IPRotationDTO) => void;
}

function PlanRotationForm({ nodes, initialNodeId, onClose, onPlanned }: PlanRotationFormProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [nodeId, setNodeId] = useState<string>(initialNodeId ? String(initialNodeId) : '');
  const [providerId, setProviderId] = useState<string>('');
  const [dnsProviderId, setDnsProviderId] = useState<string>('');
  const [domain, setDomain] = useState<string>('');

  const [allocateIpv4, setAllocateIpv4] = useState<boolean>(false);
  const [newIpv4, setNewIpv4] = useState<string>('');
  const [allocateIpv6, setAllocateIpv6] = useState<boolean>(false);
  const [newIpv6, setNewIpv6] = useState<string>('');
  const [validationError, setValidationError] = useState<string | null>(null);

  const providersQuery = useQuery({
    queryKey: queryKeys.providers.list(),
    queryFn: () => providersApi.list(),
  });

  const catalogQuery = useQuery({
    queryKey: queryKeys.providers.catalog(),
    queryFn: () => providersApi.catalog(),
  });

  const descriptorByKind = new Map((catalogQuery.data?.items ?? []).map((desc) => [desc.kind, desc]));
  const providers = providersQuery.data?.items ?? [];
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
      void queryClient.invalidateQueries({ queryKey: ['ip', 'rotations'] });
      toast({
        severity: 'success',
        title: `Rotation #${created.id} planned`,
        description: `Staged rotation ready for Pre-Cutover Gate on ${created.node_name || `node #${created.node_id}`}.`,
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
      setValidationError('Select a target node to plan the IP rotation.');
      return;
    }

    const trimmedIpv4 = allocateIpv4 ? '' : newIpv4.trim();
    const trimmedIpv6 = allocateIpv6 ? '' : newIpv6.trim();

    if (!allocateIpv4 && !allocateIpv6 && !trimmedIpv4 && !trimmedIpv6) {
      setValidationError('Specify at least one target: allocate IPv4/IPv6 or provide manual new IPv4/IPv6.');
      return;
    }

    if ((allocateIpv4 || allocateIpv6) && !providerId) {
      setValidationError(
        'Automatic IP allocation requires selecting a VM provider with IP allocation support.',
      );
      return;
    }

    if (
      (allocateIpv4 || allocateIpv6) &&
      selectedVmProvider &&
      selectedVmCapabilities &&
      !selectedVmCapabilities.can_allocate_ip
    ) {
      setValidationError(
        `Provider "${selectedVmProvider.name}" does not support automatic IP allocation (can_allocate_ip is false).`,
      );
      return;
    }

    const payload: PlanRotationRequest = {
      node_id: parsedNodeId,
    };

    if (providerId) {
      payload.provider_id = Number.parseInt(providerId, 10);
    }
    if (dnsProviderId) {
      payload.dns_provider_id = Number.parseInt(dnsProviderId, 10);
    }
    if (domain.trim()) {
      payload.domain = domain.trim();
    }
    if (allocateIpv4) {
      payload.allocate_ipv4 = true;
    } else if (trimmedIpv4) {
      payload.new_ipv4 = trimmedIpv4;
    }
    if (allocateIpv6) {
      payload.allocate_ipv6 = true;
    } else if (trimmedIpv6) {
      payload.new_ipv6 = trimmedIpv6;
    }

    planMutation.mutate(payload);
  };

  const apiErr = planMutation.error ? extractApiError(planMutation.error) : null;

  return (
    <SlideOverInspector
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      title="Plan Staged IP Rotation"
      subtitle="Create a fail-closed Plan → Gate → Cutover → Verify rotation"
      dirty={isDirty && !planMutation.isPending}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={planMutation.isPending}>
            Cancel
          </Button>
          <Button type="submit" form="plan-rotation-form" variant="primary" loading={planMutation.isPending}>
            Create Rotation Plan
          </Button>
        </>
      }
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

        <FormField id="plan-node-id" label="Target Node" required>
          <Select id="plan-node-id" name="node_id" value={nodeId} onChange={(e) => setNodeId(e.target.value)}>
            <option value="">Select node…</option>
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
            label="VM / IP Provider"
            optional
            helperText="Required when allocating new IPs automatically"
          >
            <Select
              id="plan-provider-id"
              name="provider_id"
              value={providerId}
              onChange={(e) => setProviderId(e.target.value)}
            >
              <option value="">Manual / None</option>
              {vmProviders.map((prov) => {
                const canAllocate = descriptorByKind.get(prov.kind)?.capabilities.can_allocate_ip;
                return (
                  <option key={prov.id} value={String(prov.id)}>
                    {prov.name} ({prov.kind}
                    {canAllocate ? ' · can allocate' : ''})
                  </option>
                );
              })}
            </Select>
          </FormField>

          <FormField id="plan-dns-provider-id" label="DNS Provider" optional>
            <Select
              id="plan-dns-provider-id"
              name="dns_provider_id"
              value={dnsProviderId}
              onChange={(e) => setDnsProviderId(e.target.value)}
            >
              <option value="">No DNS update</option>
              {dnsProviders.map((prov) => (
                <option key={prov.id} value={String(prov.id)}>
                  {prov.name} ({prov.kind})
                </option>
              ))}
            </Select>
          </FormField>
        </div>

        <FormField id="plan-domain" label="DNS Domain" optional helperText="FQDN to update during cutover">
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

        {/* IPv4 Section (Mutually Exclusive) */}
        <div className="flex flex-col gap-3 rounded-[12px] border border-white/8 bg-[#111118] p-3.5">
          <span className="type-header text-[#A0A4B8]">IPv4 Target (Mutually Exclusive)</span>

          <label className="flex cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={allocateIpv4}
              onChange={(e) => {
                const checked = e.target.checked;
                setAllocateIpv4(checked);
                if (checked) {
                  setNewIpv4('');
                }
              }}
              className="size-4 accent-[#7B61FF]"
            />
            <span className="type-table text-[#F8FAFC]">Allocate new IPv4 via provider</span>
          </label>

          <FormField
            id="plan-new-ipv4"
            label="Manual New IPv4"
            optional
            helperText={
              allocateIpv4
                ? 'Disabled while Allocate IPv4 is selected'
                : 'Provide an explicit target IPv4 address'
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
                if (e.target.value.trim()) {
                  setAllocateIpv4(false);
                }
              }}
              placeholder="203.0.113.105…"
            />
          </FormField>
        </div>

        {/* IPv6 Section (Mutually Exclusive) */}
        <div className="flex flex-col gap-3 rounded-[12px] border border-white/8 bg-[#111118] p-3.5">
          <span className="type-header text-[#A0A4B8]">IPv6 Target (Mutually Exclusive)</span>

          <label className="flex cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={allocateIpv6}
              onChange={(e) => {
                const checked = e.target.checked;
                setAllocateIpv6(checked);
                if (checked) {
                  setNewIpv6('');
                }
              }}
              className="size-4 accent-[#7B61FF]"
            />
            <span className="type-table text-[#F8FAFC]">Allocate new IPv6 via provider</span>
          </label>

          <FormField
            id="plan-new-ipv6"
            label="Manual New IPv6"
            optional
            helperText={
              allocateIpv6
                ? 'Disabled while Allocate IPv6 is selected'
                : 'Provide an explicit target IPv6 address'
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
                if (e.target.value.trim()) {
                  setAllocateIpv6(false);
                }
              }}
              placeholder="2001:db8:20::105…"
            />
          </FormField>
        </div>
      </form>
    </SlideOverInspector>
  );
}

export function PlanRotationModal({
  open,
  onOpenChange,
  nodes,
  initialNodeId = null,
  onPlanned,
}: PlanRotationModalProps) {
  if (!open) return null;
  return (
    <PlanRotationForm
      nodes={nodes}
      initialNodeId={initialNodeId}
      onClose={() => onOpenChange(false)}
      onPlanned={onPlanned}
    />
  );
}
