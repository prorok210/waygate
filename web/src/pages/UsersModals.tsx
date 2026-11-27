import type { FormEvent } from "react";
import type {
  ChainDTO,
  SlotDTO,
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
  UserStatus,
  UserSubscriptionDTO
} from "../api/types";
import { AlertIcon, CopyIcon, ExternalLinkIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { SafeQrImage } from "../components/SafeQrImage";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { addDaysISO, toDatetimeLocalValue, toSafeHttpUrl } from "../utils/format";
import {
  resolveEgressRouteLabel,
  type SubFormatKey,
  type SubscriptionFormState,
  type UserAccountFormState
} from "./usersHelpers";

function ExpiryPresets({
  currentExpireAt,
  onSelect
}: {
  currentExpireAt: string;
  onSelect: (nextIsoLocal: string) => void;
}) {
  const { t } = useI18n();
  const baseIso = currentExpireAt ? `${currentExpireAt}:00Z` : null;
  return (
    <div className="wg-btn-group" style={{ marginTop: 4 }}>
      {[
        { label: t("users.preset7d"), days: 7 },
        { label: t("users.preset30d"), days: 30 },
        { label: t("users.preset90d"), days: 90 }
      ].map((preset) => (
        <button
          key={preset.days}
          type="button"
          className="wg-btn wg-btn-sm"
          onClick={() => onSelect(toDatetimeLocalValue(addDaysISO(baseIso, preset.days)))}
        >
          {preset.label}
        </button>
      ))}
      <button type="button" className="wg-btn wg-btn-sm" onClick={() => onSelect("")}>
        {t("users.presetClear")}
      </button>
    </div>
  );
}

function EgressRouteSelect({
  id,
  value,
  slots,
  onChange
}: {
  id: string;
  value: string;
  slots: SlotDTO[];
  onChange: (next: string) => void;
}) {
  const { t } = useI18n();
  const slotNumbers = Array.from(
    new Set([0, ...slots.map((s) => s.slot), Number(value) || 0])
  ).sort((a, b) => a - b);
  return (
    <Select
      id={id}
      value={value}
      options={slotNumbers.map((num) => ({
        value: String(num),
        label: resolveEgressRouteLabel(num, slots, t)
      }))}
      onChange={onChange}
    />
  );
}

function ChainSelectionCheckboxes({
  idPrefix,
  chains,
  selectedChainIds,
  onToggle
}: {
  idPrefix: string;
  chains: ChainDTO[];
  selectedChainIds: number[];
  onToggle: (chainId: number, checked: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-field">
      <span>{t("users.fieldChains")}</span>
      {chains.length === 0 ? (
        <span className="wg-field-hint">{t("users.noChainsAvailable")}</span>
      ) : (
        <div className="wg-btn-group">
          {chains.map((chain) => {
            const checked = selectedChainIds.includes(chain.id);
            return (
              <label key={chain.id} className="wg-checkbox wg-chip-check">
                <input
                  id={`${idPrefix}${chain.id}`}
                  type="checkbox"
                  checked={checked}
                  onChange={(e) => onToggle(chain.id, e.target.checked)}
                />
                <span>{chain.label || chain.name}</span>
                {!chain.enabled ? (
                  <span className="wg-badge wg-badge-warn">{t("common.disabled")}</span>
                ) : null}
              </label>
            );
          })}
        </div>
      )}
      <span className="wg-field-hint">{t("users.fieldChainsHint")}</span>
    </div>
  );
}

function toggleChainSelection(current: number[], chainId: number, checked: boolean): number[] {
  if (checked) {
    return current.includes(chainId) ? current : [...current, chainId];
  }
  return current.filter((id) => id !== chainId);
}

function InitialSubscriptionFields({
  form,
  slots,
  chains,
  onChange
}: {
  form: UserAccountFormState;
  slots: SlotDTO[];
  chains: ChainDTO[];
  onChange: (next: UserAccountFormState) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-nested-panel wg-form">
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-user-init-sub-name">{t("users.fieldDeviceName")}</label>
          <input
            id="wg-user-init-sub-name"
            className="wg-input"
            maxLength={64}
            value={form.subName}
            onChange={(e) => onChange({ ...form, subName: e.target.value })}
            placeholder="default"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-user-init-sub-status">{t("users.fieldStatus")}</label>
          <Select
            id="wg-user-init-sub-status"
            value={form.subStatus}
            options={[
              { value: "active", label: t("users.status_active") },
              { value: "disabled", label: t("users.status_disabled") },
              { value: "expired", label: t("users.status_expired") },
              { value: "limited", label: t("users.status_limited") }
            ]}
            onChange={(val) => onChange({ ...form, subStatus: val as SubscriptionStatus })}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-user-init-sub-slot">{t("users.fieldEgressRoute")}</label>
          <EgressRouteSelect
            id="wg-user-init-sub-slot"
            value={form.assignedSlot}
            slots={slots}
            onChange={(assignedSlot) => onChange({ ...form, assignedSlot })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-user-init-sub-note">{t("users.fieldNote")}</label>
          <input
            id="wg-user-init-sub-note"
            className="wg-input"
            maxLength={512}
            value={form.subNote}
            onChange={(e) => onChange({ ...form, subNote: e.target.value })}
            placeholder={t("users.fieldNotePlaceholder")}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-user-init-sub-limit">{t("users.fieldTrafficLimit")}</label>
          <input
            id="wg-user-init-sub-limit"
            className="wg-input"
            type="number"
            min={0}
            step="any"
            value={form.trafficLimitGiB}
            onChange={(e) => onChange({ ...form, trafficLimitGiB: e.target.value })}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-user-init-sub-reset">{t("users.fieldResetStrategy")}</label>
          <Select
            id="wg-user-init-sub-reset"
            value={form.trafficResetStrategy}
            options={[
              { value: "none", label: t("users.cadence_none") },
              { value: "day", label: t("users.cadence_day") },
              { value: "week", label: t("users.cadence_week") },
              { value: "month", label: t("users.cadence_month") }
            ]}
            onChange={(val) =>
              onChange({
                ...form,
                trafficResetStrategy: val as TrafficResetStrategy
              })
            }
          />
        </div>
      </div>

      <div className="wg-field">
        <label htmlFor="wg-user-init-sub-expire">{t("users.fieldExpiresAt")}</label>
        <input
          id="wg-user-init-sub-expire"
          className="wg-input"
          type="datetime-local"
          value={form.expireAt}
          onChange={(e) => onChange({ ...form, expireAt: e.target.value })}
        />
        <ExpiryPresets
          currentExpireAt={form.expireAt}
          onSelect={(expireAt) => onChange({ ...form, expireAt })}
        />
      </div>

      <ChainSelectionCheckboxes
        idPrefix="wg-user-init-sub-chain-"
        chains={chains}
        selectedChainIds={form.chainIds}
        onToggle={(chainId, checked) =>
          onChange({
            ...form,
            chainIds: toggleChainSelection(form.chainIds, chainId, checked),
            chainsTouched: true
          })
        }
      />

      <label className="wg-checkbox">
        <input
          type="checkbox"
          checked={form.allowDirect}
          onChange={(e) => onChange({ ...form, allowDirect: e.target.checked })}
        />
        {t("users.fieldDirectExit")}
      </label>
    </div>
  );
}

export function UserAccountModal({
  open,
  form,
  slots,
  chains = [],
  saving,
  modalError = null,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: UserAccountFormState;
  slots: SlotDTO[];
  chains?: ChainDTO[];
  saving: boolean;
  modalError?: string | null;
  onChange: (next: UserAccountFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const isCreate = form.id === null;

  return (
    <Modal
      open={open}
      title={isCreate ? t("users.modalCreateUser") : t("users.modalEditUser")}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}

        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-u-username">{t("users.fieldUsername")}</label>
            <input
              id="wg-u-username"
              className="wg-input"
              required
              maxLength={64}
              value={form.username}
              onChange={(e) => onChange({ ...form, username: e.target.value })}
              placeholder={t("users.fieldUsernamePlaceholder")}
            />
            <span className="wg-field-hint">{t("users.fieldUsernameHint")}</span>
          </div>
          <div className="wg-field">
            <label htmlFor="wg-u-status">{t("users.fieldStatus")}</label>
            <Select
              id="wg-u-status"
              value={form.status}
              options={[
                { value: "active", label: t("users.status_active") },
                { value: "disabled", label: t("users.status_disabled") }
              ]}
              onChange={(val) => onChange({ ...form, status: val as UserStatus })}
            />
          </div>
        </div>

        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-u-display">{t("users.fieldDisplayName")}</label>
            <input
              id="wg-u-display"
              className="wg-input"
              value={form.displayName}
              onChange={(e) => onChange({ ...form, displayName: e.target.value })}
              placeholder={t("users.fieldDisplayNamePlaceholder")}
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-u-tg">{t("users.fieldTelegramId")}</label>
            <input
              id="wg-u-tg"
              className="wg-input wg-mono"
              value={form.telegramId}
              onChange={(e) => onChange({ ...form, telegramId: e.target.value })}
              placeholder={t("users.fieldTelegramPlaceholder")}
            />
          </div>
        </div>

        <div className="wg-field">
          <label htmlFor="wg-u-note">{t("users.fieldNote")}</label>
          <input
            id="wg-u-note"
            className="wg-input"
            maxLength={512}
            value={form.note}
            onChange={(e) => onChange({ ...form, note: e.target.value })}
            placeholder={t("users.fieldNotePlaceholder")}
          />
        </div>

        {isCreate ? (
          <>
            <label className="wg-checkbox">
              <input
                type="checkbox"
                checked={form.createFirstSub}
                onChange={(e) => onChange({ ...form, createFirstSub: e.target.checked })}
              />
              {t("users.createFirstSubToggle")}
            </label>
            {form.createFirstSub ? (
              <InitialSubscriptionFields
                form={form}
                slots={slots}
                chains={chains}
                onChange={onChange}
              />
            ) : null}
          </>
        ) : null}

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? t("common.saving") : t("common.save")}
          </button>
        </div>
      </form>
    </Modal>
  );
}

function SubscriptionIdentityFields({
  form,
  users,
  isCreate,
  onChange
}: {
  form: SubscriptionFormState;
  users: UserDTO[];
  isCreate: boolean;
  onChange: (next: SubscriptionFormState) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      {isCreate ? (
        <div className="wg-field">
          <label htmlFor="wg-sub-user">{t("users.fieldOwnerUser")}</label>
          <Select
            id="wg-sub-user"
            required
            disabled={form.userLocked}
            placeholder={t("users.fieldSelectUser")}
            value={form.userId}
            options={[
              { value: "", label: t("users.fieldSelectUser") },
              ...users.map((u) => ({
                value: String(u.id),
                label: u.display_name ? `${u.display_name} (@${u.username})` : u.username
              }))
            ]}
            onChange={(val) => onChange({ ...form, userId: val })}
          />
        </div>
      ) : null}

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-sub-name">{t("users.fieldDeviceName")}</label>
          <input
            id="wg-sub-name"
            className="wg-input"
            maxLength={64}
            value={form.name}
            onChange={(e) => onChange({ ...form, name: e.target.value })}
            placeholder="default"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sub-status">{t("users.fieldStatus")}</label>
          <Select
            id="wg-sub-status"
            value={form.status}
            options={[
              { value: "active", label: t("users.status_active") },
              { value: "disabled", label: t("users.status_disabled") },
              { value: "expired", label: t("users.status_expired") },
              { value: "limited", label: t("users.status_limited") }
            ]}
            onChange={(val) => onChange({ ...form, status: val as SubscriptionStatus })}
          />
        </div>
      </div>
    </>
  );
}

function SubscriptionFormFields({
  form,
  users,
  slots,
  chains,
  isCreate,
  onChange
}: {
  form: SubscriptionFormState;
  users: UserDTO[];
  slots: SlotDTO[];
  chains: ChainDTO[];
  isCreate: boolean;
  onChange: (next: SubscriptionFormState) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <SubscriptionIdentityFields
        form={form}
        users={users}
        isCreate={isCreate}
        onChange={onChange}
      />

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-sub-slot">{t("users.fieldEgressRoute")}</label>
          <EgressRouteSelect
            id="wg-sub-slot"
            value={form.assignedSlot}
            slots={slots}
            onChange={(assignedSlot) =>
              onChange({ ...form, assignedSlot, assignedSlotTouched: true })
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sub-limit">{t("users.fieldTrafficLimit")}</label>
          <input
            id="wg-sub-limit"
            className="wg-input"
            type="number"
            min={0}
            step="any"
            value={form.trafficLimitGiB}
            onChange={(e) => onChange({ ...form, trafficLimitGiB: e.target.value })}
          />
        </div>
      </div>

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-sub-reset">{t("users.fieldResetStrategy")}</label>
          <Select
            id="wg-sub-reset"
            value={form.trafficResetStrategy}
            options={[
              { value: "none", label: t("users.cadence_none") },
              { value: "day", label: t("users.cadence_day") },
              { value: "week", label: t("users.cadence_week") },
              { value: "month", label: t("users.cadence_month") }
            ]}
            onChange={(val) =>
              onChange({
                ...form,
                trafficResetStrategy: val as TrafficResetStrategy
              })
            }
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sub-note">{t("users.fieldNote")}</label>
          <input
            id="wg-sub-note"
            className="wg-input"
            maxLength={512}
            value={form.note}
            onChange={(e) => onChange({ ...form, note: e.target.value })}
            placeholder={t("users.fieldNotePlaceholder")}
          />
        </div>
      </div>

      <div className="wg-field">
        <label htmlFor="wg-sub-expire">{t("users.fieldExpiresAt")}</label>
        <input
          id="wg-sub-expire"
          className="wg-input"
          type="datetime-local"
          value={form.expireAt}
          onChange={(e) => onChange({ ...form, expireAt: e.target.value })}
        />
        <ExpiryPresets
          currentExpireAt={form.expireAt}
          onSelect={(expireAt) => onChange({ ...form, expireAt })}
        />
      </div>

      <ChainSelectionCheckboxes
        idPrefix="wg-sub-chain-"
        chains={chains}
        selectedChainIds={form.chainIds}
        onToggle={(chainId, checked) =>
          onChange({
            ...form,
            chainIds: toggleChainSelection(form.chainIds, chainId, checked),
            chainsTouched: true
          })
        }
      />

      <label className="wg-checkbox">
        <input
          type="checkbox"
          checked={form.allowDirect}
          onChange={(e) =>
            onChange({ ...form, allowDirect: e.target.checked, allowDirectTouched: true })
          }
        />
        {t("users.fieldDirectExit")}
      </label>
    </>
  );
}

export function SubscriptionFormModal({
  open,
  form,
  users,
  slots,
  chains = [],
  saving,
  modalError = null,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: SubscriptionFormState;
  users: UserDTO[];
  slots: SlotDTO[];
  chains?: ChainDTO[];
  saving: boolean;
  modalError?: string | null;
  onChange: (next: SubscriptionFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const isCreate = form.id === null;

  return (
    <Modal
      open={open}
      title={isCreate ? t("users.modalCreateSub") : t("users.modalEditSub")}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}

        <SubscriptionFormFields
          form={form}
          users={users}
          slots={slots}
          chains={chains}
          isCreate={isCreate}
          onChange={onChange}
        />
        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? t("common.saving") : t("common.save")}
          </button>
        </div>
      </form>
    </Modal>
  );
}

export function SubscriptionLinksModal({
  subscription,
  subData,
  loading,
  subTab,
  onTabChange,
  onCopy,
  onClose
}: {
  subscription: SubscriptionDTO | null;
  subData: UserSubscriptionDTO | null;
  loading: boolean;
  subTab: SubFormatKey;
  onTabChange: (tab: SubFormatKey) => void;
  onCopy: (text: string, label: string) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const activeFormatUrl = subData ? subData.formats[subTab] : "";
  const isRelativeSubUrl = Boolean(subData?.sub_url.startsWith("/"));
  const safeSubHref = toSafeHttpUrl(subData?.sub_url);
  const safeFormatHref = toSafeHttpUrl(activeFormatUrl);
  const titleName = subscription
    ? `${subscription.username} · ${subscription.name}`
    : t("users.colSubscriptions");

  const formatTabs: Array<{ key: SubFormatKey; label: string }> = [
    { key: "vless", label: t("users.subFormatVless") },
    { key: "singbox", label: t("users.subFormatSingbox") },
    { key: "clash", label: t("users.subFormatClash") },
    { key: "html", label: t("users.subFormatHtml") },
    { key: "json", label: t("users.subFormatJson") }
  ];

  return (
    <Modal
      open={subscription !== null}
      title={t("users.subModalTitle", { name: titleName })}
      onClose={onClose}
    >
      {loading ? (
        <div className="wg-empty">{t("common.loading")}</div>
      ) : subData ? (
        <div className="wg-form">
          {isRelativeSubUrl ? (
            <div className="wg-banner wg-banner-warn" role="status">
              <div className="wg-banner-content">
                <AlertIcon size={16} />
                <span>{t("users.subRelativeUrlWarn")}</span>
              </div>
            </div>
          ) : null}
          <div className="wg-field">
            <label>{t("users.subLinkLabel")}</label>
            <div className="wg-btn-group">
              <input className="wg-input wg-mono" readOnly value={subData.sub_url} />
              <button
                type="button"
                className="wg-btn wg-btn-primary wg-btn-sm"
                onClick={() => onCopy(subData.sub_url, t("users.subLinkLabel"))}
              >
                <CopyIcon size={14} />
                {t("common.copy")}
              </button>
              {safeSubHref ? (
                <a
                  className="wg-btn wg-btn-sm"
                  href={safeSubHref}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <ExternalLinkIcon size={14} />
                  {t("common.open")}
                </a>
              ) : null}
            </div>
          </div>

          <SafeQrImage qrSvg={subData.qr_svg} alt={t("users.subQrAlt", { name: titleName })} />

          <div className="wg-field">
            <label>{t("users.subFormatsLabel")}</label>
            <div
              className="wg-segmented wg-segmented-wrap"
              role="tablist"
              aria-label={t("users.subFormatsLabel")}
            >
              {formatTabs.map((tab) => (
                <button
                  key={tab.key}
                  type="button"
                  role="tab"
                  aria-selected={subTab === tab.key}
                  className={subTab === tab.key ? "is-active" : ""}
                  onClick={() => onTabChange(tab.key)}
                >
                  {tab.label}
                </button>
              ))}
            </div>
            <div className="wg-btn-group" style={{ marginTop: 8 }}>
              <input className="wg-input wg-mono" readOnly value={activeFormatUrl} />
              <button
                type="button"
                className="wg-btn wg-btn-sm"
                onClick={() => onCopy(activeFormatUrl, subTab.toUpperCase())}
              >
                <CopyIcon size={14} />
                {t("common.copy")}
              </button>
              {safeFormatHref ? (
                <a
                  className="wg-btn wg-btn-sm"
                  href={safeFormatHref}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <ExternalLinkIcon size={14} />
                  {t("common.open")}
                </a>
              ) : null}
            </div>
          </div>
        </div>
      ) : (
        <div className="wg-empty">{t("users.subNoData")}</div>
      )}
    </Modal>
  );
}
