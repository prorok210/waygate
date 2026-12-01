import { useState } from 'react';
import type { GatewayDTO, NodeDTO, ProbeResultDTO } from '@/api/types';
import {
  Button,
  Dialog,
  FormField,
  InlineAlertBanner,
  Probe,
  Select,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useProbeGatewayMutation } from '../hooks/useGatewayMutations';
import { IngressProtocolBadge } from './IngressProtocolBadge';

export interface GatewayProbeDialogProps {
  gateway: GatewayDTO | null;
  nodes?: NodeDTO[];
  onClose: () => void;
}

function GatewayProbeDialogBody({
  gateway,
  nodes,
  onClose,
}: {
  gateway: GatewayDTO;
  nodes: NodeDTO[];
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [nodeId, setNodeId] = useState<string>('0');
  const [probeUrl, setProbeUrl] = useState('');
  const [probeResult, setProbeResult] = useState<ProbeResultDTO | null>(null);
  const [requestError, setRequestError] = useState<string | null>(null);

  const probeMutation = useProbeGatewayMutation({
    onSuccess: (res) => {
      setRequestError(null);
      setProbeResult(res);
    },
    onError: (msg) => {
      setProbeResult(null);
      setRequestError(msg);
    },
  });

  const handleRunProbe = () => {
    const parsedNode = Number.parseInt(nodeId, 10);
    probeMutation.mutate({
      id: gateway.id,
      body: {
        node_id: Number.isFinite(parsedNode) && parsedNode > 0 ? parsedNode : undefined,
        probe_url: probeUrl.trim() || undefined,
      },
    });
  };

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      title={t('gateways.probeDialogTitle')}
      description={t('gateways.probeDialogDesc', { name: gateway.name })}
      closeLabel={t('gateways.probeDialogCloseAria')}
      footer={
        <>
          <Button variant="secondary" size="md" onClick={onClose}>
            {t('common.close')}
          </Button>
          <Button
            variant="primary"
            size="md"
            leftIcon={<Probe size={15} />}
            loading={probeMutation.isPending}
            onClick={handleRunProbe}
          >
            {t('gateways.runProbe')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center gap-2 rounded-md border border-line-hairline bg-surface px-3.5 py-2.5">
          <IngressProtocolBadge protocol={gateway.protocol} />
          <span translate="no" className="type-mono-sm text-fg">
            {gateway.name}
          </span>
          <span translate="no" className="type-mono-sm text-fg-muted">
            {gateway.summary?.host ?? '—'}:{gateway.summary?.port ?? '—'}
          </span>
        </div>

        <FormField
          id="probe-node-select"
          label={t('gateways.probeNodeLabel')}
          helperText={t('gateways.probeNodeHelper')}
        >
          <Select id="probe-node-select" value={nodeId} onChange={(e) => setNodeId(e.target.value)}>
            <option value="0">{t('gateways.probeNodeAuto')}</option>
            {nodes.map((n) => (
              <option key={n.id} value={String(n.id)}>
                {n.name} ({n.public_ipv4 || n.agent_addr})
              </option>
            ))}
          </Select>
        </FormField>

        <FormField
          id="probe-url-input"
          label={t('gateways.probeUrlLabel')}
          optional
          optionalLabel={t('common.optional')}
          helperText={t('gateways.probeUrlHelper')}
        >
          <TextInput
            id="probe-url-input"
            monospace
            placeholder={t('gateways.probeUrlPlaceholder')}
            value={probeUrl}
            onChange={(e) => setProbeUrl(e.target.value)}
          />
        </FormField>

        {requestError ? <InlineAlertBanner severity="error" message={requestError} /> : null}

        {probeResult ? (
          <div className="rounded-md border border-line-hairline bg-input p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <StatusBadge
                variant={probeResult.ok ? 'up' : 'failed'}
                label={probeResult.ok ? t('gateways.probeSucceeded') : t('gateways.probeFailed')}
              />
              <span className="type-mono-sm text-fg">{probeResult.rtt_ms} ms</span>
            </div>
            {probeResult.ok ? (
              <p className="type-mono-sm mt-2 text-ok">
                {t('gateways.egressIpLabel', { ip: probeResult.egress_ip || '—' })}
              </p>
            ) : (
              <p className="type-meta mt-2 text-crit">
                {probeResult.error || t('gateways.probeErrorFallback')}
              </p>
            )}
          </div>
        ) : null}
      </div>
    </Dialog>
  );
}

export function GatewayProbeDialog({ gateway, nodes = [], onClose }: GatewayProbeDialogProps) {
  if (!gateway) return null;
  return <GatewayProbeDialogBody key={gateway.id} gateway={gateway} nodes={nodes} onClose={onClose} />;
}
