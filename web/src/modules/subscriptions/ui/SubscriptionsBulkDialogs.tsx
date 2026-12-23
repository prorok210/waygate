import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { Button, ConfirmDialog, Dialog, FormField, InlineAlertBanner, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';

export type BulkDialogKind = 'group' | 'chains' | 'expiry' | 'reset' | 'enable' | 'disable' | null;

export interface SubscriptionsBulkDialogsProps {
  kind: BulkDialogKind;
  selectedCount: number;
  accessGroups: readonly Schemas['AccessGroupDTO'][];
  chains: readonly Schemas['ChainDTO'][];
  isPending: boolean;
  onClose: () => void;
  onApply: (payload: Omit<Schemas['BulkSubscriptionsRequest'], 'subscription_ids'>) => Promise<unknown>;
}

function BulkDialogBody({
  kind,
  selectedCount,
  accessGroups,
  chains,
  isPending,
  onClose,
  onApply,
}: Omit<SubscriptionsBulkDialogsProps, 'kind'> & { kind: Exclude<BulkDialogKind, null> }) {
  const { t } = useI18n();
  const [groupIdStr, setGroupIdStr] = useState('');
  const [chainIds, setChainIds] = useState<number[]>([]);
  const [daysStr, setDaysStr] = useState('30');
  const [daysError, setDaysError] = useState<string | null>(null);

  if (kind === 'reset') {
    return (
      <ConfirmDialog
        open
        onOpenChange={(next) => !next && onClose()}
        variant="destructive"
        title={t('subscriptions.bulk.resetConfirmTitle', { count: selectedCount })}
        description={t('subscriptions.bulk.resetConfirmDesc')}
        confirmLabel={t('subscriptions.bulk.resetTraffic')}
        cancelLabel={t('common.cancel')}
        loading={isPending}
        onConfirm={async () => {
          try {
            await onApply({ action: 'reset_traffic' });
            onClose();
          } catch {
            // Toast already reported by mutation onError handler.
          }
        }}
      />
    );
  }

  if (kind === 'disable') {
    return (
      <ConfirmDialog
        open
        onOpenChange={(next) => !next && onClose()}
        variant="destructive"
        title={t('subscriptions.bulk.statusConfirmTitle', { count: selectedCount })}
        description={t('subscriptions.bulk.statusConfirmDesc', {
          status: t('subscriptions.statuses.disabled'),
        })}
        confirmLabel={t('subscriptions.bulk.disable')}
        cancelLabel={t('common.cancel')}
        loading={isPending}
        onConfirm={async () => {
          try {
            await onApply({ action: 'set_status', status: 'disabled' });
            onClose();
          } catch {
            // Toast already reported by mutation onError handler.
          }
        }}
      />
    );
  }

  if (kind === 'enable') {
    return (
      <Dialog
        open
        onOpenChange={(next) => !next && onClose()}
        size="sm"
        title={t('subscriptions.bulk.statusConfirmTitle', { count: selectedCount })}
        closeLabel={t('common.close')}
        footer={() => (
          <>
            <Button variant="ghost" size="md" disabled={isPending} onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button
              variant="primary"
              size="md"
              loading={isPending}
              onClick={() =>
                void onApply({ action: 'set_status', status: 'active' }).then(onClose, () => undefined)
              }
            >
              {t('subscriptions.bulk.enable')}
            </Button>
          </>
        )}
      >
        <p className="type-table text-fg-secondary">
          {t('subscriptions.bulk.statusConfirmDesc', {
            status: t('subscriptions.statuses.active'),
          })}
        </p>
      </Dialog>
    );
  }

  const submitDialog = async () => {
    try {
      if (kind === 'group') {
        await onApply({
          action: 'assign_access_group',
          access_group_id: groupIdStr ? Number.parseInt(groupIdStr, 10) : null,
        });
      } else if (kind === 'chains') {
        await onApply({ action: 'set_chains', chain_ids: chainIds });
      } else if (kind === 'expiry') {
        const trimmed = daysStr.trim();
        const days = Number(trimmed);
        if (!trimmed || !Number.isInteger(days) || days < 1 || days > 3650) {
          setDaysError(t('subscriptions.bulk.extendDaysLabel'));
          return;
        }
        setDaysError(null);
        await onApply({ action: 'extend_expiry_days', extend_days: days });
      }
      onClose();
    } catch {
      // Toast already reported by mutation onError handler.
    }
  };

  const title =
    kind === 'group'
      ? t('subscriptions.bulk.dialogTitleAssignGroup', { count: selectedCount })
      : kind === 'chains'
        ? t('subscriptions.bulk.dialogTitleSetChains', { count: selectedCount })
        : t('subscriptions.bulk.dialogTitleExtendExpiry', { count: selectedCount });

  return (
    <Dialog
      open
      onOpenChange={(next) => !next && onClose()}
      size="sm"
      title={title}
      closeLabel={t('common.close')}
      footer={() => (
        <>
          <Button variant="ghost" size="md" disabled={isPending} onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button variant="primary" size="md" loading={isPending} onClick={() => void submitDialog()}>
            {t('subscriptions.bulk.applyAction')}
          </Button>
        </>
      )}
    >
      {kind === 'group' ? (
        <FormField id="bulk-group" label={t('subscriptions.accessGroups.groupLabel')}>
          <Select id="bulk-group" value={groupIdStr} onChange={(e) => setGroupIdStr(e.target.value)}>
            <option value="">{t('subscriptions.accessGroups.noneOption')}</option>
            {accessGroups.map((g) => (
              <option key={g.id} value={String(g.id)}>
                {g.name}
              </option>
            ))}
          </Select>
        </FormField>
      ) : kind === 'chains' ? (
        <div className="flex max-h-52 flex-col gap-1.5 overflow-y-auto">
          {chains.map((chain) => (
            <label
              key={chain.id}
              className="waygate-touch-target flex min-h-10 cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 hover:bg-elevated"
            >
              <input
                type="checkbox"
                checked={chainIds.includes(chain.id)}
                onChange={() =>
                  setChainIds((prev) =>
                    prev.includes(chain.id) ? prev.filter((id) => id !== chain.id) : [...prev, chain.id],
                  )
                }
                className="size-4 accent-accent"
              />
              <span translate="no" className="type-table text-fg">
                {chain.name}
              </span>
            </label>
          ))}
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          {daysError ? <InlineAlertBanner severity="error" message={daysError} /> : null}
          <FormField id="bulk-days" label={t('subscriptions.bulk.extendDaysLabel')}>
            <TextInput
              id="bulk-days"
              type="number"
              min="1"
              max="3650"
              step="1"
              inputMode="numeric"
              value={daysStr}
              onChange={(e) => {
                setDaysStr(e.target.value);
                if (daysError) setDaysError(null);
              }}
              hasError={Boolean(daysError)}
            />
          </FormField>
        </div>
      )}
    </Dialog>
  );
}

export function SubscriptionsBulkDialogs(props: SubscriptionsBulkDialogsProps) {
  if (!props.kind) return null;
  return <BulkDialogBody key={props.kind} {...props} kind={props.kind} />;
}
