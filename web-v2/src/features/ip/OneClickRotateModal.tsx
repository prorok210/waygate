import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { nodesApi, queryKeys } from '../../api/queries';
import type { IPFamily, NodeDTO, NodeRotateIPResponse } from '../../api/types';
import {
  Button,
  ConfirmDialog,
  FormField,
  InlineAlertBanner,
  Select,
  SlideOverInspector,
  StatusBadge,
  useToast,
} from '../../components/ui';
import { extractApiError } from './ipUtils';

export interface OneClickRotateModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodes: readonly NodeDTO[];
  initialNodeId?: number | null;
}

interface OneClickRotateFormProps {
  nodes: readonly NodeDTO[];
  initialNodeId: number | null;
  onClose: () => void;
}

function OneClickRotateForm({ nodes, initialNodeId, onClose }: OneClickRotateFormProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [nodeId, setNodeId] = useState<string>(initialNodeId ? String(initialNodeId) : '');
  const [family, setFamily] = useState<IPFamily>('ipv4');
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [validationError, setValidationError] = useState<string | null>(null);
  const [result, setResult] = useState<NodeRotateIPResponse | null>(null);

  const rotateMutation = useMutation({
    mutationFn: ({ targetNodeId, targetFamily }: { targetNodeId: number; targetFamily: IPFamily }) =>
      nodesApi.rotateIp(targetNodeId, { family: targetFamily }),
    onSuccess: (res) => {
      setConfirmOpen(false);
      setResult(res);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      void queryClient.invalidateQueries({ queryKey: ['ip', 'checks'] });
      toast({
        severity: res.dns_error || res.reconcile_error ? 'warning' : 'success',
        title: `One-click IP rotation complete`,
        description: `${res.old_ip} → ${res.new_ip}`,
      });
    },
    onError: (err) => {
      setConfirmOpen(false);
      const parsed = extractApiError(err);
      toast({
        severity: 'error',
        title: 'One-click rotation failed',
        description: parsed.message,
      });
    },
  });

  const handleOpenConfirm = () => {
    setValidationError(null);
    const parsedNodeId = Number.parseInt(nodeId, 10);
    if (!Number.isFinite(parsedNodeId) || parsedNodeId <= 0) {
      setValidationError('Select a node before executing one-click IP rotation.');
      return;
    }
    setConfirmOpen(true);
  };

  const selectedNode = nodes.find((n) => String(n.id) === nodeId) ?? null;
  const apiErr = rotateMutation.error ? extractApiError(rotateMutation.error) : null;

  return (
    <SlideOverInspector
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      title="One-Click Node IP Rotate"
      subtitle="Automated provider IP rotation bypassing staged Gate & Verify"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={rotateMutation.isPending}>
            {result ? 'Done' : 'Cancel'}
          </Button>
          {!result ? (
            <Button variant="danger" loading={rotateMutation.isPending} onClick={handleOpenConfirm}>
              Rotate Node IP
            </Button>
          ) : null}
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <InlineAlertBanner
          severity="warning"
          message="One-click rotation immediately executes provider IP rotation, DNS update, and cluster reconcile in one request without staged Gate/Verify checkpoints."
        />

        {validationError ? <InlineAlertBanner severity="error" message={validationError} /> : null}
        {apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={apiErr.code}
            message={apiErr.message}
            retryAfterSec={apiErr.retryAfterSec}
          />
        ) : null}

        <FormField id="oneclick-node-id" label="Target Node" required>
          <Select
            id="oneclick-node-id"
            name="node_id"
            value={nodeId}
            disabled={Boolean(result)}
            onChange={(e) => setNodeId(e.target.value)}
          >
            <option value="">Select node…</option>
            {nodes.map((node) => (
              <option key={node.id} value={String(node.id)}>
                {node.name} ({node.public_ipv4 || node.public_domain || node.agent_addr})
              </option>
            ))}
          </Select>
        </FormField>

        <FormField id="oneclick-family" label="IP Family" required>
          <Select
            id="oneclick-family"
            name="family"
            value={family}
            disabled={Boolean(result)}
            onChange={(e) => setFamily(e.target.value as IPFamily)}
          >
            <option value="ipv4">IPv4</option>
            <option value="ipv6">IPv6</option>
          </Select>
        </FormField>

        {result ? (
          <div className="flex flex-col gap-3 rounded-[12px] border border-[#34D399]/35 bg-[#0D0D14] p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="type-heading text-[#F8FAFC]">Rotation Summary</span>
              <StatusBadge variant="completed" label={result.ok ? 'Rotated' : 'Partial'} size="sm" />
            </div>

            <div className="flex items-center justify-between gap-2 rounded-[8px] border border-white/6 bg-[#111118] px-3 py-2">
              <span className="type-meta text-[#A0A4B8]">{result.family.toUpperCase()}</span>
              <span translate="no" className="type-mono-sm num text-[#F8FAFC]">
                {result.old_ip} → <span className="text-[#34D399]">{result.new_ip}</span>
              </span>
            </div>

            <div className="flex flex-wrap gap-1.5">
              {result.steps_completed.map((step) => (
                <StatusBadge key={step} variant="in_sync" label={step} size="sm" />
              ))}
            </div>

            <div className="flex flex-col gap-1 text-[0.75rem] text-[#A0A4B8]">
              <span>
                DNS Updated: <strong className="text-[#F8FAFC]">{result.dns_updated ? 'Yes' : 'No'}</strong>
                {result.dns_domain ? ` (${result.dns_domain})` : ''}
              </span>
              <span>
                Cluster Reconciled:{' '}
                <strong className="text-[#F8FAFC]">{result.reconciled ? 'Yes' : 'No'}</strong>
              </span>
            </div>

            {result.dns_error ? (
              <InlineAlertBanner severity="warning" code="dns_error" message={result.dns_error} />
            ) : null}
            {result.reconcile_error ? (
              <InlineAlertBanner severity="warning" code="reconcile_error" message={result.reconcile_error} />
            ) : null}
          </div>
        ) : null}
      </div>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        variant="destructive"
        title={`Execute One-Click ${family.toUpperCase()} Rotation?`}
        description={`This immediately rotates ${family.toUpperCase()} on ${selectedNode?.name ?? 'the selected node'}, bypassing staged Pre-Cutover Gate and manual Verify checkpoints.`}
        confirmLabel="Execute One-Click Rotate"
        loading={rotateMutation.isPending}
        onConfirm={() => {
          const parsedNodeId = Number.parseInt(nodeId, 10);
          if (Number.isFinite(parsedNodeId) && parsedNodeId > 0) {
            rotateMutation.mutate({ targetNodeId: parsedNodeId, targetFamily: family });
          }
        }}
      />
    </SlideOverInspector>
  );
}

export function OneClickRotateModal({
  open,
  onOpenChange,
  nodes,
  initialNodeId = null,
}: OneClickRotateModalProps) {
  if (!open) return null;
  return (
    <OneClickRotateForm nodes={nodes} initialNodeId={initialNodeId} onClose={() => onOpenChange(false)} />
  );
}
