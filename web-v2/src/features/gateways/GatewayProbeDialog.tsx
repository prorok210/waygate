import { useState } from 'react';
import { Dialog } from 'radix-ui';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { gatewaysApi, nodesApi, queryKeys } from '../../api/queries';
import type { GatewayDTO, ProbeResultDTO } from '../../api/types';
import { Probe } from '../../components/icons';
import {
  Button,
  CloseButton,
  FormField,
  IngressProtocolBadge,
  InlineAlertBanner,
  Select,
  StatusBadge,
  TextInput,
} from '../../components/ui';

export interface GatewayProbeDialogProps {
  gateway: GatewayDTO | null;
  onClose: () => void;
}

function GatewayProbeDialogBody({ gateway, onClose }: { gateway: GatewayDTO; onClose: () => void }) {
  const queryClient = useQueryClient();

  const [nodeId, setNodeId] = useState<string>('0');
  const [probeUrl, setProbeUrl] = useState('');
  const [probeResult, setProbeResult] = useState<ProbeResultDTO | null>(null);
  const [requestError, setRequestError] = useState<string | null>(null);

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(true),
    queryFn: () => nodesApi.list(true),
  });

  const probeMutation = useMutation({
    mutationFn: () => {
      const parsedNode = Number.parseInt(nodeId, 10);
      return gatewaysApi.probe(gateway.id, {
        node_id: Number.isFinite(parsedNode) && parsedNode > 0 ? parsedNode : undefined,
        probe_url: probeUrl.trim() || undefined,
      });
    },
    onSuccess: (res) => {
      setRequestError(null);
      setProbeResult(res);
      void queryClient.invalidateQueries({ queryKey: queryKeys.gateways.all() });
    },
    onError: (err) => {
      setProbeResult(null);
      if (err instanceof ApiError) {
        setRequestError(`${err.code} (${err.status}): ${err.error}`);
      } else {
        setRequestError(err instanceof Error ? err.message : 'Probe request failed.');
      }
    },
  });

  const enabledNodes = nodesQuery.data?.items ?? [];

  return (
    <Dialog.Root
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-[rgba(4,4,8,0.72)] backdrop-blur-[2px]" />
        <Dialog.Content className="fixed top-1/2 left-1/2 z-50 w-[calc(100vw-24px)] max-w-[480px] -translate-x-1/2 -translate-y-1/2 rounded-[20px] border border-white/14 bg-[#171721] p-6 shadow-[0_16px_40px_rgba(0,0,0,0.68)] focus-visible:outline-none">
          <div className="flex items-start justify-between gap-3">
            <div className="flex flex-col gap-1">
              <Dialog.Title className="type-heading-display text-[#F8FAFC]">
                Probe External Gateway
              </Dialog.Title>
              <Dialog.Description className="type-body text-[#A0A4B8]">
                {`Execute a node-scoped egress probe through ${gateway.name}.`}
              </Dialog.Description>
            </div>
            <CloseButton aria-label="Close probe dialog" onClick={onClose} />
          </div>

          <div className="mt-4 flex flex-col gap-4">
            <div className="flex flex-wrap items-center gap-2 rounded-[12px] border border-white/8 bg-[#111118] px-3.5 py-2.5">
              <IngressProtocolBadge protocol={gateway.protocol} />
              <span translate="no" className="type-mono-sm text-[#F8FAFC]">
                {gateway.name}
              </span>
              <span translate="no" className="type-mono-sm text-[#8B8FA3]">
                {gateway.summary?.host ?? '—'}:{gateway.summary?.port ?? '—'}
              </span>
            </div>

            <FormField
              id="probe-node-select"
              label="Probe Through Node"
              helperText="Uses the selected enabled node agent, or auto-selects the default enabled node."
            >
              <Select id="probe-node-select" value={nodeId} onChange={(e) => setNodeId(e.target.value)}>
                <option value="0">Auto (default enabled node)</option>
                {enabledNodes.map((n) => (
                  <option key={n.id} value={String(n.id)}>
                    {n.name} ({n.public_ipv4 || n.agent_addr})
                  </option>
                ))}
              </Select>
            </FormField>

            <FormField
              id="probe-url-input"
              label="Probe URL"
              optional
              helperText="SSRF-protected target URL (RFC 5737 or public HTTPS endpoint)."
            >
              <TextInput
                id="probe-url-input"
                monospace
                placeholder="https://example.com/generate_204"
                value={probeUrl}
                onChange={(e) => setProbeUrl(e.target.value)}
              />
            </FormField>

            {requestError ? <InlineAlertBanner severity="error" message={requestError} /> : null}

            {probeResult ? (
              <div className="rounded-[12px] border border-white/10 bg-[#0D0D14] p-3.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <StatusBadge
                    variant={probeResult.ok ? 'up' : 'failed'}
                    label={probeResult.ok ? 'Probe Succeeded' : 'Probe Failed'}
                  />
                  <span className="type-mono-sm text-[#F8FAFC]">{probeResult.rtt_ms} ms</span>
                </div>
                {probeResult.ok ? (
                  <p className="type-mono-sm mt-2 text-[#34D399]">
                    Egress IP: {probeResult.egress_ip || '—'}
                  </p>
                ) : (
                  <p className="type-meta mt-2 text-[#F87171]">
                    {probeResult.error || 'Upstream probe returned ok: false'}
                  </p>
                )}
              </div>
            ) : null}

            <div className="flex items-center justify-end gap-2 pt-2">
              <Button variant="secondary" size="md" onClick={onClose}>
                Close
              </Button>
              <Button
                variant="primary"
                size="md"
                leftIcon={<Probe size={15} />}
                loading={probeMutation.isPending}
                onClick={() => probeMutation.mutate()}
              >
                Run Probe
              </Button>
            </div>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

export function GatewayProbeDialog({ gateway, onClose }: GatewayProbeDialogProps) {
  if (!gateway) return null;
  return <GatewayProbeDialogBody key={gateway.id} gateway={gateway} onClose={onClose} />;
}
