import type {
  ChainDTO,
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
} from '@/api/types';
import { Button, Dialog, FormField, InlineAlertBanner, Select, TextInput, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useSubscriptionForm } from '../hooks/useSubscriptionForm';
import { formatBytesCompact } from '../model/formatters';

export interface SubscriptionFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  mode: 'create' | 'edit';
  subscription?: SubscriptionDTO | null;
  defaultUserId?: number;
  users?: readonly UserDTO[];
  chains?: readonly ChainDTO[];
  chainsLoading?: boolean;
  onSuccess?: (sub: SubscriptionDTO) => void;
}

interface SubscriptionFormBodyProps {
  mode: 'create' | 'edit';
  subscription?: SubscriptionDTO | null;
  defaultUserId?: number;
  users: readonly UserDTO[];
  chains: readonly ChainDTO[];
  chainsLoading: boolean;
  onClose: () => void;
  onSuccess?: (sub: SubscriptionDTO) => void;
}

function SubscriptionFormBody({
  mode,
  subscription,
  defaultUserId,
  users,
  chains,
  chainsLoading,
  onClose,
  onSuccess,
}: SubscriptionFormBodyProps) {
  const { t } = useI18n();
  const form = useSubscriptionForm({
    mode,
    subscription,
    defaultUserId,
    onClose,
    onSuccess,
  });

  const needsUserSelector = mode === 'create' && !defaultUserId;

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      dirty={form.isDirty}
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
          <Button variant="ghost" size="md" disabled={form.isPending} onClick={requestClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="subscription-form" variant="primary" size="md" loading={form.isPending}>
            {mode === 'create' ? t('subscriptions.form.createSubmit') : t('subscriptions.form.saveSubmit')}
          </Button>
        </>
      )}
    >
      <form id="subscription-form" onSubmit={form.handleSubmit} className="flex flex-col gap-4" noValidate>
        {form.formError ? <InlineAlertBanner severity="error" message={form.formError} /> : null}

        {needsUserSelector ? (
          <FormField
            id="sub-user-id"
            label={t('subscriptions.form.userLabel')}
            required
            error={form.userError}
          >
            <Select
              id="sub-user-id"
              name="user_id"
              value={form.userIdStr}
              hasError={Boolean(form.userError)}
              onChange={(e) => form.setUserIdStr(e.target.value)}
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
        ) : null}

        <FormField
          id="sub-name"
          label={t('subscriptions.form.nameLabel')}
          required
          helperText={t('subscriptions.form.nameHelper')}
          error={form.nameError}
        >
          <TextInput
            id="sub-name"
            name="name"
            value={form.name}
            spellCheck={false}
            autoComplete="off"
            placeholder={t('subscriptions.form.namePlaceholder')}
            hasError={Boolean(form.nameError)}
            onChange={(e) => form.setName(e.target.value)}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="sub-status" label={t('subscriptions.form.statusLabel')}>
            <Select
              id="sub-status"
              name="status"
              value={form.status}
              onChange={(e) => form.setStatus(e.target.value as SubscriptionStatus)}
            >
              <option value="active">{t('subscriptions.statuses.active')}</option>
              <option value="disabled">{t('subscriptions.statuses.disabled')}</option>
              {mode === 'edit' && form.initialStatus === 'limited' ? (
                <option value="limited">{t('subscriptions.statuses.limitedQuotaReached')}</option>
              ) : null}
              {mode === 'edit' && form.initialStatus === 'expired' ? (
                <option value="expired">{t('subscriptions.statuses.expired')}</option>
              ) : null}
            </Select>
          </FormField>

          <FormField id="sub-reset-strategy" label={t('subscriptions.form.resetScheduleLabel')}>
            <Select
              id="sub-reset-strategy"
              name="traffic_reset_strategy"
              value={form.resetStrategy}
              onChange={(e) => form.setResetStrategy(e.target.value as TrafficResetStrategy)}
            >
              <option value="none">{t('subscriptions.resetScheduleOptions.none')}</option>
              <option value="day">{t('subscriptions.resetScheduleOptions.day')}</option>
              <option value="week">{t('subscriptions.resetScheduleOptions.week')}</option>
              <option value="month">{t('subscriptions.resetScheduleOptions.month')}</option>
            </Select>
          </FormField>
        </div>

        <FormField
          id="sub-traffic-limit"
          label={t('subscriptions.form.trafficLimitLabel')}
          helperText={
            form.limitGiB.trim() === ''
              ? t('subscriptions.form.trafficLimitHelperEmpty')
              : form.computedLimitBytes === 0
                ? t('subscriptions.form.trafficLimitHelperUnlimited')
                : t('subscriptions.form.trafficLimitHelperConfigured', {
                    limit: formatBytesCompact(form.computedLimitBytes),
                  })
          }
          error={form.limitError}
        >
          <div className="flex items-center gap-2">
            <TextInput
              id="sub-traffic-limit"
              name="traffic_limit_gb"
              type="number"
              min="0"
              step="0.5"
              inputMode="decimal"
              value={form.limitGiB}
              hasError={Boolean(form.limitError)}
              onChange={(e) => form.setLimitGiB(e.target.value)}
            />
            <Button variant="secondary" size="sm" onClick={() => form.setLimitGiB('0')}>
              {t('subscriptions.unlimited')}
            </Button>
          </div>
        </FormField>

        <FormField
          id="sub-expire-at"
          label={t('subscriptions.form.expirationLabel')}
          optional
          helperText={
            form.expiryMode === 'clear'
              ? t('subscriptions.form.expirationHelperClear')
              : form.expireDate
                ? t('subscriptions.form.expirationHelperSet', { date: form.expireDate })
                : t('subscriptions.form.expirationHelperNone')
          }
          error={form.expireError}
        >
          <div className="flex items-center gap-2">
            <TextInput
              id="sub-expire-at"
              name="expire_at"
              type="date"
              value={form.expireDate}
              hasError={Boolean(form.expireError)}
              onChange={(e) => form.handleExpireChange(e.target.value)}
            />
            <Button variant="secondary" size="sm" onClick={form.handleClearExpiry}>
              {t('subscriptions.form.clearExpiry')}
            </Button>
          </div>
        </FormField>

        {mode === 'edit' ? (
          <label className="waygate-touch-target flex cursor-pointer items-center gap-2.5 rounded-md border border-line-hairline bg-input px-3 py-2.5">
            <input
              type="checkbox"
              checked={form.resetTraffic}
              onChange={(e) => form.setResetTraffic(e.target.checked)}
              className="size-4 accent-accent"
            />
            <span className="type-table text-fg">{t('subscriptions.form.resetUsedTraffic')}</span>
          </label>
        ) : null}

        <fieldset className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3">
          <legend className="type-table px-1 text-fg">
            {t('subscriptions.form.routingChainsLegend', { count: form.selectedChainIds.length })}
          </legend>
          {chainsLoading ? (
            <p className="type-meta text-fg-muted">{t('subscriptions.form.loadingChains')}</p>
          ) : chains.length === 0 ? (
            <p className="type-meta text-fg-muted">{t('subscriptions.form.noChainsAvailable')}</p>
          ) : (
            <div className="flex max-h-40 flex-col gap-1.5 overflow-y-auto">
              {chains.map((chain) => {
                const checked = form.selectedChainIds.includes(chain.id);
                return (
                  <label
                    key={chain.id}
                    className="waygate-touch-target flex cursor-pointer items-center justify-between gap-2 rounded-sm px-2 py-1.5 hover:bg-elevated"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => form.handleToggleChain(chain.id)}
                        className="size-4 accent-accent"
                      />
                      <span translate="no" className="type-table truncate text-fg">
                        {chain.name}
                      </span>
                      {chain.label ? (
                        <span className="type-meta truncate text-fg-muted">· {chain.label}</span>
                      ) : null}
                    </span>
                    <span className="type-mono-sm shrink-0 text-fg-muted">:{chain.entry_port}</span>
                  </label>
                );
              })}
            </div>
          )}
          <div className="flex items-center justify-between gap-2 border-t border-line-divider pt-2">
            <span className="type-meta text-fg-muted">{t('subscriptions.form.unbindAllHint')}</span>
            {form.selectedChainIds.length > 0 ? (
              <Button variant="ghost" size="sm" onClick={form.clearChains}>
                {t('subscriptions.form.clearAll')}
              </Button>
            ) : null}
          </div>
        </fieldset>

        <FormField id="sub-note" label={t('subscriptions.form.noteLabel')} optional>
          <Textarea
            id="sub-note"
            name="note"
            rows={3}
            value={form.note}
            maxLength={512}
            placeholder={t('subscriptions.form.notePlaceholder')}
            onChange={(e) => form.setNote(e.target.value)}
          />
        </FormField>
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
      chainsLoading={chainsLoading}
      onClose={() => onOpenChange(false)}
      onSuccess={onSuccess}
    />
  );
}
