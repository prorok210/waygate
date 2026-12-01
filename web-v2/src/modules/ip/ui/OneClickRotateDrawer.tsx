import { useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import type { IPFamily, NodeDTO, NodeRotateIPResponse } from '@/api/types';
import {
  Button,
  ConfirmDialog,
  Drawer,
  FormField,
  InlineAlertBanner,
  Select,
  StatusBadge,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { extractIpApiError } from '../model/ipUtils';

export interface OneClickRotateDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodes: readonly NodeDTO[];
  initialNodeId?: number | null;
  onRotateIp: (nodeId: number, family: IPFamily) => Promise<NodeRotateIPResponse>;
}

export type OneClickRotateModalProps = OneClickRotateDrawerProps;

interface OneClickRotateFormProps {
  nodes: readonly NodeDTO[];
  initialNodeId: number | null;
  onRotateIp: (nodeId: number, family: IPFamily) => Promise<NodeRotateIPResponse>;
  onClose: () => void;
}

function OneClickRotateForm({ nodes, initialNodeId, onRotateIp, onClose }: OneClickRotateFormProps) {
  const { toast } = useToast();
  const { t } = useI18n();

  const [nodeId, setNodeId] = useState<string>(initialNodeId ? String(initialNodeId) : '');
  const [family, setFamily] = useState<IPFamily>('ipv4');
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [validationError, setValidationError] = useState<string | null>(null);
  const [result, setResult] = useState<NodeRotateIPResponse | null>(null);

  const rotateMutation = useMutation({
    mutationFn: ({ targetNodeId, targetFamily }: { targetNodeId: number; targetFamily: IPFamily }) =>
      onRotateIp(targetNodeId, targetFamily),
    onSuccess: (res) => {
      setConfirmOpen(false);
      setResult(res);
      toast({
        severity: res.dns_error || res.reconcile_error ? 'warning' : 'success',
        title: t('ip.oneClickDrawer.toastCompleteTitle'),
        description: `${res.old_ip} → ${res.new_ip}`,
      });
    },
    onError: (err) => {
      setConfirmOpen(false);
      const parsed = extractIpApiError(err);
      toast({
        severity: 'error',
        title: t('ip.oneClickDrawer.toastFailedTitle'),
        description: parsed.message,
      });
    },
  });

  const handleOpenConfirm = () => {
    setValidationError(null);
    const parsedNodeId = Number.parseInt(nodeId, 10);
    if (!Number.isFinite(parsedNodeId) || parsedNodeId <= 0) {
      setValidationError(t('ip.oneClickDrawer.valNodeRequired'));
      return;
    }
    setConfirmOpen(true);
  };

  const selectedNode = nodes.find((n) => String(n.id) === nodeId) ?? null;
  const apiErr = rotateMutation.error ? extractIpApiError(rotateMutation.error) : null;

  return (
    <Drawer
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      side="right"
      width={480}
      title={t('ip.oneClickDrawer.title')}
      subtitle={t('ip.oneClickDrawer.subtitle')}
      closeLabel={t('ip.oneClickDrawer.closeLabel')}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={rotateMutation.isPending}>
            {result ? t('ip.oneClickDrawer.done') : t('ip.oneClickDrawer.cancel')}
          </Button>
          {!result ? (
            <Button variant="danger" loading={rotateMutation.isPending} onClick={handleOpenConfirm}>
              {t('ip.oneClickDrawer.submit')}
            </Button>
          ) : null}
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <InlineAlertBanner severity="warning" message={t('ip.oneClickDrawer.warningBanner')} />

        {validationError ? <InlineAlertBanner severity="error" message={validationError} /> : null}
        {apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={apiErr.code}
            message={apiErr.message}
            retryAfterSec={apiErr.retryAfterSec}
          />
        ) : null}

        <FormField id="oneclick-node-id" label={t('ip.oneClickDrawer.nodeLabel')} required>
          <Select
            id="oneclick-node-id"
            name="node_id"
            value={nodeId}
            disabled={Boolean(result)}
            onChange={(e) => setNodeId(e.target.value)}
          >
            <option value="">{t('ip.oneClickDrawer.nodePlaceholder')}</option>
            {nodes.map((node) => (
              <option key={node.id} value={String(node.id)}>
                {node.name} ({node.public_ipv4 || node.public_domain || node.agent_addr})
              </option>
            ))}
          </Select>
        </FormField>

        <FormField id="oneclick-family" label={t('ip.oneClickDrawer.familyLabel')} required>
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
          <div className="flex flex-col gap-3 rounded-md border border-ok/35 bg-input p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="type-heading text-fg">{t('ip.oneClickDrawer.summaryHeading')}</span>
              <StatusBadge
                variant="completed"
                label={result.ok ? t('ip.oneClickDrawer.badgeRotated') : t('ip.oneClickDrawer.badgePartial')}
                size="sm"
              />
            </div>

            <div className="flex items-center justify-between gap-2 rounded-sm border border-line-divider bg-surface px-3 py-2">
              <span className="type-meta text-fg-secondary">{result.family.toUpperCase()}</span>
              <span translate="no" className="type-mono-sm num text-fg">
                {result.old_ip} → <span className="text-ok">{result.new_ip}</span>
              </span>
            </div>

            <div className="flex flex-wrap gap-1.5">
              {result.steps_completed.map((step) => (
                <StatusBadge key={step} variant="in_sync" label={step} size="sm" />
              ))}
            </div>

            <div className="flex flex-col gap-1 text-[0.75rem] text-fg-secondary">
              <span>
                {t('ip.oneClickDrawer.dnsUpdated')}{' '}
                <strong className="text-fg">
                  {result.dns_updated ? t('ip.oneClickDrawer.yes') : t('ip.oneClickDrawer.no')}
                </strong>
                {result.dns_domain ? ` (${result.dns_domain})` : ''}
              </span>
              <span>
                {t('ip.oneClickDrawer.reconciled')}{' '}
                <strong className="text-fg">
                  {result.reconciled ? t('ip.oneClickDrawer.yes') : t('ip.oneClickDrawer.no')}
                </strong>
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
        title={t('ip.oneClickDrawer.confirmTitle', { family: family.toUpperCase() })}
        description={t('ip.oneClickDrawer.confirmDesc', {
          family: family.toUpperCase(),
          node: selectedNode?.name ?? t('ip.oneClickDrawer.confirmNodeFallback'),
        })}
        confirmLabel={t('ip.oneClickDrawer.confirmLabel')}
        loading={rotateMutation.isPending}
        onConfirm={() => {
          const parsedNodeId = Number.parseInt(nodeId, 10);
          if (Number.isFinite(parsedNodeId) && parsedNodeId > 0) {
            rotateMutation.mutate({ targetNodeId: parsedNodeId, targetFamily: family });
          }
        }}
      />
    </Drawer>
  );
}

export function OneClickRotateDrawer({
  open,
  onOpenChange,
  nodes,
  initialNodeId = null,
  onRotateIp,
}: OneClickRotateDrawerProps) {
  if (!open) return null;
  return (
    <OneClickRotateForm
      nodes={nodes}
      initialNodeId={initialNodeId}
      onRotateIp={onRotateIp}
      onClose={() => onOpenChange(false)}
    />
  );
}

export const OneClickRotateModal = OneClickRotateDrawer;
