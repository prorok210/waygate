import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Select, TextInput, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatChainEntryPortSummary, resolveChainEntryPort } from '@/modules/chains';
import { useSubscriptionForm } from '../hooks/useSubscriptionForm';
import { formatBytesCompact } from '../model/formatters';
import { SubscriptionAccessFields } from './SubscriptionAccessFields';

export interface SubscriptionFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  mode: 'create' | 'edit';
  subscription?: Schemas['SubscriptionDTO'] | null;
  defaultUserId?: number;
  users?: readonly Schemas['UserDTO'][];
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
  accessGroups?: readonly Schemas['AccessGroupDTO'][];
  chainsLoading?: boolean;
  onSuccess?: (sub: Schemas['SubscriptionDTO']) => void;
}

interface SubscriptionFormBodyProps {
  mode: 'create' | 'edit';
  subscription?: Schemas['SubscriptionDTO'] | null;
  defaultUserId?: number;
  users: readonly Schemas['UserDTO'][];
  chains: readonly Schemas['ChainDTO'][];
  nodes: readonly Schemas['NodeDTO'][];
  accessGroups: readonly Schemas['AccessGroupDTO'][];
  chainsLoading: boolean;
  onClose: () => void;
  onSuccess?: (sub: Schemas['SubscriptionDTO']) => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function SubscriptionFormBody({
  mode,
  subscription,
  defaultUserId,
  users,
  chains,
  nodes,
  accessGroups,
  chainsLoading,
  onClose,
  onSuccess,
}: SubscriptionFormBodyProps) {
  const { t, lang } = useI18n();
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const formState = useSubscriptionForm({
    mode,
    subscription,
    defaultUserId,
    onClose,
    onSuccess,
  });
  const {
    form,
    initialStatus,
    expiryMode,
    selectedChainIds,
    handleExpireChange,
    handleClearExpiry,
    handleToggleChain,
    clearChains,
    formError,
    isDirty,
    computedLimitBytes,
    isPending,
    handleSubmit,
  } = formState;

  const needsUserSelector = mode === 'create' && !defaultUserId;

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      dirty={isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.close')}
      title={
        mode === 'create'
          ? t('subscriptions.form.createTitle')
          : t('subscriptions.form.editTitle', { name: subscription?.name ?? '' })
      }
      description={
        mode === 'edit' && subscription
          ? `${subscription.username} · ${subscription.xray_email}`
          : t('subscriptions.form.createSubtitle')
      }
      footer={({ requestClose }) => (
        <>
          <Button variant="ghost" size="md" disabled={isPending} onClick={requestClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="subscription-form" variant="primary" size="md" loading={isPending}>
            {mode === 'create' ? t('subscriptions.form.createSubmit') : t('subscriptions.form.saveSubmit')}
          </Button>
        </>
      )}
    >
      <form id="subscription-form" onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        {needsUserSelector ? (
          <form.Field name="userIdStr">
            {(field) => {
              const error = firstErrorString(field.state.meta.errors);
              return (
                <FormField id="sub-user-id" label={t('subscriptions.form.userLabel')} required error={error}>
                  <Select
                    id="sub-user-id"
                    name="user_id"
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
                    <option value="">{t('subscriptions.form.selectUser')}</option>
                    {users.map((u) => (
                      <option key={u.id} value={String(u.id)}>
                        {u.username}
                        {u.display_name ? ` (${u.display_name})` : ''}
                      </option>
                    ))}
                  </Select>
                </FormField>
              );
            }}
          </form.Field>
        ) : null}

        <form.Field name="name">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="sub-name"
                label={t('subscriptions.form.nameLabel')}
                optional
                helperText={t('subscriptions.form.nameHelper')}
                error={error}
              >
                <TextInput
                  id="sub-name"
                  name="name"
                  value={field.state.value}
                  spellCheck={false}
                  autoComplete="off"
                  placeholder={t('subscriptions.form.namePlaceholder')}
                  hasError={Boolean(error)}
                  onChange={(e) => {
                    field.handleChange(e.target.value);
                    if (field.state.meta.errorMap.onSubmit || field.state.meta.errorMap.onServer) {
                      field.setMeta((prev) => ({
                        ...prev,
                        errorMap: { ...prev.errorMap, onSubmit: undefined, onServer: undefined },
                      }));
                    }
                  }}
                />
              </FormField>
            );
          }}
        </form.Field>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <form.Field name="status">
            {(field) => (
              <FormField id="sub-status" label={t('subscriptions.form.statusLabel')}>
                <Select
                  id="sub-status"
                  name="status"
                  value={field.state.value}
                  onChange={(e) => field.handleChange(e.target.value as Schemas['SubscriptionStatus'])}
                >
                  <option value="active">{t('subscriptions.statuses.active')}</option>
                  <option value="disabled">{t('subscriptions.statuses.disabled')}</option>
                  {mode === 'edit' && initialStatus === 'limited' ? (
                    <option value="limited">{t('subscriptions.statuses.limitedQuotaReached')}</option>
                  ) : null}
                  {mode === 'edit' && initialStatus === 'expired' ? (
                    <option value="expired">{t('subscriptions.statuses.expired')}</option>
                  ) : null}
                </Select>
              </FormField>
            )}
          </form.Field>

          <form.Field name="resetStrategy">
            {(field) => (
              <FormField id="sub-reset-strategy" label={t('subscriptions.form.resetScheduleLabel')}>
                <Select
                  id="sub-reset-strategy"
                  name="traffic_reset_strategy"
                  value={field.state.value}
                  onChange={(e) => field.handleChange(e.target.value as Schemas['TrafficResetStrategy'])}
                >
                  <option value="none">{t('subscriptions.resetScheduleOptions.none')}</option>
                  <option value="day">{t('subscriptions.resetScheduleOptions.day')}</option>
                  <option value="week">{t('subscriptions.resetScheduleOptions.week')}</option>
                  <option value="month">{t('subscriptions.resetScheduleOptions.month')}</option>
                </Select>
              </FormField>
            )}
          </form.Field>
        </div>

        <form.Field name="limitGiB">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            const setLimit = (val: string) => {
              field.handleChange(val);
              if (field.state.meta.errorMap.onSubmit) {
                field.setMeta((prev) => ({
                  ...prev,
                  errorMap: { ...prev.errorMap, onSubmit: undefined },
                }));
              }
            };
            return (
              <FormField
                id="sub-traffic-limit"
                label={t('subscriptions.form.trafficLimitLabel')}
                helperText={
                  field.state.value.trim() === ''
                    ? t('subscriptions.form.trafficLimitHelperEmpty')
                    : computedLimitBytes === 0
                      ? t('subscriptions.form.trafficLimitHelperUnlimited')
                      : t('subscriptions.form.trafficLimitHelperConfigured', {
                          limit: formatBytesCompact(computedLimitBytes, lang),
                        })
                }
                error={error}
              >
                <div className="flex items-center gap-2">
                  <TextInput
                    id="sub-traffic-limit"
                    name="traffic_limit_gb"
                    type="number"
                    min="0"
                    step="0.5"
                    inputMode="decimal"
                    value={field.state.value}
                    hasError={Boolean(error)}
                    onChange={(e) => setLimit(e.target.value)}
                  />
                  <Button variant="secondary" size="sm" onClick={() => setLimit('0')}>
                    {t('subscriptions.unlimited')}
                  </Button>
                </div>
              </FormField>
            );
          }}
        </form.Field>

        <form.Field name="expireDate">
          {(field) => {
            const error = firstErrorString(field.state.meta.errors);
            return (
              <FormField
                id="sub-expire-at"
                label={t('subscriptions.form.expirationLabel')}
                optional
                optionalLabel={t('common.optional')}
                helperText={
                  expiryMode === 'clear'
                    ? t('subscriptions.form.expirationHelperClear')
                    : field.state.value
                      ? t('subscriptions.form.expirationHelperSet', { date: field.state.value })
                      : t('subscriptions.form.expirationHelperNone')
                }
                error={error}
              >
                <div className="flex items-center gap-2">
                  <TextInput
                    id="sub-expire-at"
                    name="expire_at"
                    type="date"
                    value={field.state.value}
                    hasError={Boolean(error)}
                    onChange={(e) => handleExpireChange(e.target.value)}
                  />
                  <Button variant="secondary" size="sm" onClick={handleClearExpiry}>
                    {t('subscriptions.form.clearExpiry')}
                  </Button>
                </div>
              </FormField>
            );
          }}
        </form.Field>

        {mode === 'edit' ? (
          <form.Field name="resetTraffic">
            {(field) => (
              <label className="waygate-touch-target flex cursor-pointer items-center gap-2.5 rounded-md border border-line-hairline bg-input px-3 py-2.5">
                <input
                  type="checkbox"
                  checked={field.state.value}
                  onChange={(e) => field.handleChange(e.target.checked)}
                  className="size-4 accent-accent"
                />
                <span className="type-table text-fg">{t('subscriptions.form.resetUsedTraffic')}</span>
              </label>
            )}
          </form.Field>
        ) : null}

        <fieldset className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3">
          <legend className="type-table px-1 text-fg">
            {t('subscriptions.form.routingChainsLegend', { count: selectedChainIds.length })}
          </legend>
          {chainsLoading ? (
            <p className="type-meta text-fg-muted">{t('subscriptions.form.loadingChains')}</p>
          ) : chains.length === 0 ? (
            <p className="type-meta text-fg-muted">{t('subscriptions.form.noChainsAvailable')}</p>
          ) : (
            <div className="flex max-h-40 flex-col gap-1.5 overflow-y-auto">
              {chains.map((chain) => {
                const checked = selectedChainIds.includes(chain.id);
                const entryPortLabel = formatChainEntryPortSummary(
                  resolveChainEntryPort({
                    entryPort: chain.entry_port,
                    hops: chain.hops,
                    nodesById,
                    clientInboundTag: chain.client_inbound_tag,
                  }),
                  t('chains.entryPortDefaultTag'),
                );
                return (
                  <label
                    key={chain.id}
                    className="waygate-touch-target flex cursor-pointer items-center justify-between gap-2 rounded-sm px-2 py-1.5 hover:bg-elevated"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => handleToggleChain(chain.id)}
                        className="size-4 accent-accent"
                      />
                      <span translate="no" className="type-table truncate text-fg">
                        {chain.name}
                      </span>
                      {chain.label ? (
                        <span className="type-meta truncate text-fg-muted">· {chain.label}</span>
                      ) : null}
                    </span>
                    <span className="type-mono-sm shrink-0 text-fg-muted">{entryPortLabel}</span>
                  </label>
                );
              })}
            </div>
          )}
          <div className="flex items-center justify-between gap-2 border-t border-line-divider pt-2">
            <span className="type-meta text-fg-muted">{t('subscriptions.form.unbindAllHint')}</span>
            {selectedChainIds.length > 0 ? (
              <Button variant="ghost" size="sm" onClick={clearChains}>
                {t('subscriptions.form.clearAll')}
              </Button>
            ) : null}
          </div>
        </fieldset>

        <SubscriptionAccessFields
          accessGroups={accessGroups}
          accessGroupIdStr={formState.accessGroupIdStr}
          maxDevicesStr={formState.maxDevicesStr}
          hwidMode={formState.hwidMode}
          onAccessGroupChange={formState.setAccessGroupIdStr}
          onMaxDevicesChange={formState.setMaxDevicesStr}
          onHWIDModeChange={formState.setHWIDMode}
        />

        <form.Field name="note">
          {(field) => (
            <FormField
              id="sub-note"
              label={t('subscriptions.form.noteLabel')}
              optional
              optionalLabel={t('common.optional')}
            >
              <Textarea
                id="sub-note"
                name="note"
                rows={3}
                value={field.state.value}
                maxLength={512}
                placeholder={t('subscriptions.form.notePlaceholder')}
                onChange={(e) => field.handleChange(e.target.value)}
              />
            </FormField>
          )}
        </form.Field>
      </form>
    </Dialog>
  );
}

export function SubscriptionFormDrawer({
  open,
  onOpenChange,
  mode,
  subscription,
  defaultUserId,
  users = [],
  chains = [],
  nodes = [],
  accessGroups = [],
  chainsLoading = false,
  onSuccess,
}: SubscriptionFormDrawerProps) {
  if (!open) return null;

  return (
    <SubscriptionFormBody
      key={`${mode}-${subscription?.id ?? 'new'}-${defaultUserId ?? 'any'}`}
      mode={mode}
      subscription={subscription}
      defaultUserId={defaultUserId}
      users={users}
      chains={chains}
      nodes={nodes}
      accessGroups={accessGroups}
      chainsLoading={chainsLoading}
      onClose={() => onOpenChange(false)}
      onSuccess={onSuccess}
    />
  );
}
