import type {
  IPFamily,
  IPRotationDTO,
  NodeBoundProviderDTO,
  NodeDTO,
  NodeRotateIPResponse,
  ProviderDTO,
} from '@/api/types';
import { Button, ConfirmDialog, Dialog, InlineAlertBanner, SegmentedControl, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useChangeNodeIPForm } from '../hooks/useChangeNodeIPForm';
import type { ChangeIPMode } from '../model/ipForm.schema';
import {
  ChangeNodeIPDnsSection,
  ChangeNodeIPManualSection,
  ChangeNodeIPQuickSection,
} from './ChangeNodeIPSections';

export interface ChangeNodeIPDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  node: NodeDTO;
  ipProvider: NodeBoundProviderDTO | null;
  dnsProvider: NodeBoundProviderDTO | null;
  dnsProviders?: readonly ProviderDTO[];
  onQuickRotate: (family: IPFamily) => Promise<NodeRotateIPResponse>;
  onPlanned?: (rotation: IPRotationDTO) => void;
  onQuickRotated?: (result: NodeRotateIPResponse) => void;
}

interface ChangeNodeIPFormProps extends Omit<ChangeNodeIPDrawerProps, 'open' | 'onOpenChange'> {
  onClose: () => void;
}

function ChangeNodeIPForm({
  node,
  ipProvider,
  dnsProvider,
  dnsProviders,
  onQuickRotate,
  onPlanned,
  onQuickRotated,
  onClose,
}: ChangeNodeIPFormProps) {
  const { t } = useI18n();
  const state = useChangeNodeIPForm({
    node,
    ipProvider,
    dnsProvider,
    dnsProviders,
    onQuickRotate,
    onPlanned,
    onQuickRotated,
    onClose,
  });

  const isQuickMode = state.mode === 'provider' && state.strategy === 'quick_rotate';
  const isStagedAllocateMode = state.mode === 'provider' && state.strategy === 'staged_allocate';
  const flowSteps = ipProvider?.capabilities.rotation_flow ?? [];

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="lg"
      title={t('ip.changeDrawer.title', { name: node.name })}
      description={t('ip.changeDrawer.subtitle')}
      closeLabel={t('ip.changeDrawer.closeLabel')}
      dirty={state.isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      footer={({ requestClose }) =>
        state.quickRotateResult ? (
          <Button variant="primary" onClick={onClose}>
            {t('ip.changeDrawer.done')}
          </Button>
        ) : (
          <>
            <Button variant="secondary" onClick={requestClose} disabled={state.isPending}>
              {t('ip.changeDrawer.cancel')}
            </Button>
            <Button type="submit" form="change-node-ip-form" variant="primary" loading={state.isPending}>
              {isQuickMode ? t('ip.changeDrawer.submitQuickRotate') : t('ip.changeDrawer.submitPlan')}
            </Button>
          </>
        )
      }
    >
      <form id="change-node-ip-form" noValidate onSubmit={state.handleSubmit} className="flex flex-col gap-4">
        {state.validationError ? (
          <InlineAlertBanner severity="error" message={state.validationError} />
        ) : null}
        {state.apiErr ? (
          <InlineAlertBanner
            severity="error"
            code={state.apiErr.code}
            message={state.apiErr.message}
            retryAfterSec={state.apiErr.retryAfterSec}
          />
        ) : null}

        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-line-hairline bg-surface px-3.5 py-2.5">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <span translate="no" className="type-mono-sm text-fg">
              IPv4: {node.public_ipv4 || '—'}
            </span>
            <span translate="no" className="type-mono-sm text-fg">
              IPv6: {node.public_ipv6 || '—'}
            </span>
          </div>
          {ipProvider ? (
            <StatusBadge
              variant={state.hasProviderAuto ? 'in_sync' : 'muted'}
              label={`${ipProvider.name} (${ipProvider.kind})`}
              size="sm"
            />
          ) : (
            <StatusBadge variant="muted" label={t('ip.changeDrawer.noVmProviderBadge')} size="sm" />
          )}
        </div>

        {state.hasProviderAuto ? (
          <SegmentedControl<ChangeIPMode>
            aria-label={t('ip.changeDrawer.modeSwitchAria')}
            size="md"
            disabled={Boolean(state.quickRotateResult) || state.isPending}
            value={state.mode}
            onValueChange={state.setMode}
            options={[
              { value: 'provider', label: t('ip.changeDrawer.modeProvider') },
              { value: 'manual', label: t('ip.changeDrawer.modeManual') },
            ]}
          />
        ) : (
          <InlineAlertBanner severity="info" message={t('ip.changeDrawer.manualOnlyNotice')} />
        )}

        {isQuickMode ? (
          <ChangeNodeIPQuickSection state={state} flowSteps={flowSteps} dnsProvider={dnsProvider} />
        ) : null}

        {isStagedAllocateMode ? (
          <>
            <InlineAlertBanner
              severity="info"
              message={t('ip.changeDrawer.stagedAllocateNotice', {
                provider: ipProvider?.name ?? '',
              })}
            />

            <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
              <span className="type-header text-fg-secondary">{t('ip.changeDrawer.allocateHeading')}</span>
              <state.form.Field name="allocateIpv4">
                {(field) => (
                  <label className="flex min-h-11 cursor-pointer items-center gap-2.5">
                    <input
                      type="checkbox"
                      checked={field.state.value}
                      onChange={(e) => field.handleChange(e.target.checked)}
                      className="size-4 accent-accent"
                    />
                    <span className="type-table text-fg">{t('ip.changeDrawer.allocateIpv4Label')}</span>
                  </label>
                )}
              </state.form.Field>
              <state.form.Field name="allocateIpv6">
                {(field) => (
                  <label className="flex min-h-11 cursor-pointer items-center gap-2.5">
                    <input
                      type="checkbox"
                      checked={field.state.value}
                      onChange={(e) => field.handleChange(e.target.checked)}
                      className="size-4 accent-accent"
                    />
                    <span className="type-table text-fg">{t('ip.changeDrawer.allocateIpv6Label')}</span>
                  </label>
                )}
              </state.form.Field>
            </div>

            <ChangeNodeIPDnsSection state={state} />
          </>
        ) : null}

        {state.mode === 'manual' ? <ChangeNodeIPManualSection state={state} /> : null}
      </form>

      <ConfirmDialog
        open={state.confirmOpen}
        onOpenChange={state.setConfirmOpen}
        variant="destructive"
        title={t('ip.changeDrawer.confirmTitle', { family: state.family.toUpperCase() })}
        description={t('ip.changeDrawer.confirmDesc', {
          family: state.family.toUpperCase(),
          node: node.name,
        })}
        confirmLabel={t('ip.changeDrawer.confirmLabel')}
        loading={state.isPending}
        onConfirm={state.confirmQuickRotate}
      />
    </Dialog>
  );
}

export function ChangeNodeIPDrawer({
  open,
  onOpenChange,
  node,
  ipProvider,
  dnsProvider,
  dnsProviders,
  onQuickRotate,
  onPlanned,
  onQuickRotated,
}: ChangeNodeIPDrawerProps) {
  if (!open) return null;
  return (
    <ChangeNodeIPForm
      node={node}
      ipProvider={ipProvider}
      dnsProvider={dnsProvider}
      dnsProviders={dnsProviders}
      onQuickRotate={onQuickRotate}
      onPlanned={onPlanned}
      onQuickRotated={onQuickRotated}
      onClose={() => onOpenChange(false)}
    />
  );
}
