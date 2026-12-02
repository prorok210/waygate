import type { IPFamily, NodeDTO, NodeRotateIPResponse } from '@/api/types';
import {
  Button,
  ConfirmDialog,
  Dialog,
  FormField,
  InlineAlertBanner,
  Select,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOneClickRotateForm } from '../hooks/useOneClickRotateForm';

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

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function OneClickRotateForm({ nodes, initialNodeId, onRotateIp, onClose }: OneClickRotateFormProps) {
  const { t } = useI18n();
  const {
    form,
    family,
    selectedNode,
    confirmOpen,
    setConfirmOpen,
    result,
    apiErr,
    isDirty,
    isPending,
    handleOpenConfirm,
    confirmRotate,
  } = useOneClickRotateForm({ nodes, initialNodeId, onRotateIp });

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      title={t('ip.oneClickDrawer.title')}
      description={t('ip.oneClickDrawer.subtitle')}
      closeLabel={t('ip.oneClickDrawer.closeLabel')}
      dirty={isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" onClick={requestClose} disabled={isPending}>
            {result ? t('ip.oneClickDrawer.done') : t('ip.oneClickDrawer.cancel')}
          </Button>
          {!result ? (
            <Button variant="danger" loading={isPending} onClick={handleOpenConfirm}>
              {t('ip.oneClickDrawer.submit')}
            </Button>
          ) : null}
        </>
      )}
    >
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          handleOpenConfirm();
        }}
      >
        <InlineAlertBanner severity="warning" message={t('ip.oneClickDrawer.warningBanner')} />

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
              <FormField
                id="oneclick-node-id"
                label={t('ip.oneClickDrawer.nodeLabel')}
                required
                error={error}
              >
                <Select
                  id="oneclick-node-id"
                  name="node_id"
                  value={field.state.value}
                  disabled={Boolean(result)}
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
                  <option value="">{t('ip.oneClickDrawer.nodePlaceholder')}</option>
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

        <form.Field name="family">
          {(field) => (
            <FormField id="oneclick-family" label={t('ip.oneClickDrawer.familyLabel')} required>
              <Select
                id="oneclick-family"
                name="family"
                value={field.state.value}
                disabled={Boolean(result)}
                onChange={(e) => field.handleChange(e.target.value as IPFamily)}
              >
                <option value="ipv4">IPv4</option>
                <option value="ipv6">IPv6</option>
              </Select>
            </FormField>
          )}
        </form.Field>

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
      </form>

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
        loading={isPending}
        onConfirm={confirmRotate}
      />
    </Dialog>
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
