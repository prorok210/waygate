import { useEffect, useRef, useState, type FormEvent } from "react";
import { createPortal } from "react-dom";
import type {
  ChainDTO,
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
  UserStatus,
  UserSubscriptionDTO
} from "../api/types";
import {
  AlertIcon,
  CloseIcon,
  CopyIcon,
  EditIcon,
  ExternalLinkIcon
} from "../components/Icons";
import { Modal } from "../components/Modal";
import {
  handleModalKeyDown,
  isModalFocusable,
  isTopmostDialog,
  MODAL_FOCUSABLE_SELECTOR
} from "../components/modalHelpers";
import { SafeQrImage } from "../components/SafeQrImage";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import {
  addDaysISO,
  formatBytes,
  formatDateTime,
  toDatetimeLocalValue,
  toSafeHttpUrl
} from "../utils/format";
import {
  buildClientDeepLinks,
  statusBadgeClass,
  usersLabel,
  type SubFormatKey,
  type SubscriptionFormState,
  type UserAccountFormState
} from "./usersHelpers";
import { ConnectedIpBadge } from "./UsersSections";

const EXPIRY_PRESETS = [
  { days: 7, key: "users.preset7d" as const },
  { days: 30, key: "users.preset30d" as const },
  { days: 90, key: "users.preset90d" as const },
  { days: 365, key: "users.preset1y" as const }
];

function ExpiryField({
  inputId,
  expireAt,
  onChange
}: {
  inputId: string;
  expireAt: string;
  onChange: (nextIsoLocal: string) => void;
}) {
  const { t } = useI18n();
  const [customMode, setCustomMode] = useState(false);
  const [selectedDays, setSelectedDays] = useState<number | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const isNever = expireAt === "" && !customMode;
  const showDateInput = customMode || expireAt !== "";

  function handleSelectNever() {
    setCustomMode(false);
    setSelectedDays(null);
    onChange("");
  }

  function handleSelectPreset(days: number) {
    setCustomMode(false);
    setSelectedDays(days);
    onChange(toDatetimeLocalValue(addDaysISO(null, days)));
  }

  function handleSelectCustom() {
    setCustomMode(true);
    setSelectedDays(null);
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(() => inputRef.current?.focus());
    }
  }

  return (
    <div className="wg-field">
      {showDateInput ? (
        <label htmlFor={inputId}>{t("users.fieldExpiresAt")}</label>
      ) : (
        <span className="wg-small" style={{ fontWeight: 600, color: "var(--text-secondary)" }}>
          {t("users.fieldExpiresAt")}
        </span>
      )}
      <div className="wg-btn-group">
        <button
          type="button"
          className={`wg-btn wg-btn-sm ${isNever ? "is-active" : ""}`.trim()}
          aria-pressed={isNever}
          onClick={handleSelectNever}
        >
          {t("users.presetNever")}
        </button>
        {EXPIRY_PRESETS.map((preset) => {
          const active = selectedDays === preset.days && expireAt !== "";
          return (
            <button
              key={preset.days}
              type="button"
              className={`wg-btn wg-btn-sm ${active ? "is-active" : ""}`.trim()}
              aria-pressed={active}
              onClick={() => handleSelectPreset(preset.days)}
            >
              {t(preset.key)}
            </button>
          );
        })}
        <button
          type="button"
          className={`wg-btn wg-btn-sm ${showDateInput && selectedDays === null ? "is-active" : ""}`.trim()}
          aria-pressed={showDateInput && selectedDays === null}
          onClick={handleSelectCustom}
        >
          {t("users.presetCustom")}
        </button>
      </div>
      {showDateInput ? (
        <input
          ref={inputRef}
          id={inputId}
          className="wg-input"
          type="datetime-local"
          value={expireAt}
          onChange={(e) => {
            setSelectedDays(null);
            setCustomMode(true);
            onChange(e.target.value);
          }}
        />
      ) : null}
    </div>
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
  chains,
  onChange
}: {
  form: UserAccountFormState;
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

      <ExpiryField
        inputId="wg-user-init-sub-expire"
        expireAt={form.expireAt}
        onChange={(expireAt) => onChange({ ...form, expireAt })}
      />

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
    </div>
  );
}

export function UserAccountModal({
  open,
  form,
  chains = [],
  saving,
  modalError = null,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: UserAccountFormState;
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
              <InitialSubscriptionFields form={form} chains={chains} onChange={onChange} />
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
  chains,
  isCreate,
  onChange
}: {
  form: SubscriptionFormState;
  users: UserDTO[];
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

      <ExpiryField
        inputId="wg-sub-expire"
        expireAt={form.expireAt}
        onChange={(expireAt) => onChange({ ...form, expireAt })}
      />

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
    </>
  );
}

export function SubscriptionFormModal({
  open,
  form,
  users,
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

export function ExtendSubscriptionModal({
  subscription,
  days,
  saving,
  modalError = null,
  onDaysChange,
  onClose,
  onSubmit
}: {
  subscription: SubscriptionDTO | null;
  days: string;
  saving: boolean;
  modalError?: string | null;
  onDaysChange: (nextDays: string) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t, lang } = useI18n();
  const parsedDays = Number(days);
  const validDays = Number.isInteger(parsedDays) && parsedDays > 0 && parsedDays <= 3650;
  const previewExpiry =
    subscription && validDays ? addDaysISO(subscription.expire_at, parsedDays) : null;

  return (
    <Modal
      open={subscription !== null}
      small
      title={
        subscription
          ? `${usersLabel(lang, "extendModalTitle")}: ${subscription.name}`
          : usersLabel(lang, "extendModalTitle")
      }
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}

        <div className="wg-field">
          <label htmlFor="wg-extend-days">{usersLabel(lang, "extendDurationLabel")}</label>
          <div className="wg-btn-group">
            {EXPIRY_PRESETS.map((preset) => {
              const active = parsedDays === preset.days;
              return (
                <button
                  key={preset.days}
                  type="button"
                  className={`wg-btn wg-btn-sm ${active ? "is-active" : ""}`.trim()}
                  aria-pressed={active}
                  onClick={() => onDaysChange(String(preset.days))}
                >
                  {t(preset.key)}
                </button>
              );
            })}
          </div>
          <input
            id="wg-extend-days"
            className="wg-input wg-mono"
            type="number"
            min={1}
            max={3650}
            step={1}
            required
            value={days}
            onChange={(e) => onDaysChange(e.target.value)}
          />
        </div>

        {subscription ? (
          <div className="wg-users-extend-preview">
            <div>
              <div className="wg-users-drawer-stat-label">
                {usersLabel(lang, "extendCurrentExpiry")}
              </div>
              <div className="wg-users-drawer-stat-val wg-mono">
                {subscription.expire_at
                  ? formatDateTime(subscription.expire_at)
                  : t("users.noExpiry")}
              </div>
            </div>
            <div>
              <div className="wg-users-drawer-stat-label">
                {usersLabel(lang, "extendNewExpiry")}
              </div>
              <div className="wg-users-drawer-stat-val wg-mono">
                {previewExpiry ? formatDateTime(previewExpiry) : "—"}
              </div>
            </div>
          </div>
        ) : null}

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button
            type="submit"
            className="wg-btn wg-btn-primary"
            disabled={saving || !validDays}
          >
            {saving ? t("common.saving") : usersLabel(lang, "actionExtend")}
          </button>
        </div>
      </form>
    </Modal>
  );
}

function getDrawerFocusables(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll<HTMLElement>(MODAL_FOCUSABLE_SELECTOR)).filter(
    isModalFocusable
  );
}

function SubscriptionDrawerStats({ subscription }: { subscription: SubscriptionDTO }) {
  const { t, lang } = useI18n();
  return (
    <div className="wg-users-drawer-stats">
      <div className="wg-users-drawer-stat">
        <span className="wg-users-drawer-stat-label">
          {usersLabel(lang, "colConnectedIp")}
        </span>
        <div className="wg-users-drawer-stat-val">
          <ConnectedIpBadge ip={subscription.connected_ip} />
        </div>
      </div>
      <div className="wg-users-drawer-stat">
        <span className="wg-users-drawer-stat-label">{t("users.colTraffic")}</span>
        <span className="wg-users-drawer-stat-val wg-mono">
          {formatBytes(subscription.traffic_used_bytes)} /{" "}
          {subscription.traffic_limit_bytes > 0
            ? formatBytes(subscription.traffic_limit_bytes)
            : "∞"}
        </span>
      </div>
      <div className="wg-users-drawer-stat">
        <span className="wg-users-drawer-stat-label">{t("users.colExpires")}</span>
        <span className="wg-users-drawer-stat-val wg-mono">
          {subscription.expire_at
            ? formatDateTime(subscription.expire_at)
            : t("users.noExpiry")}
        </span>
      </div>
      <div className="wg-users-drawer-stat">
        <span className="wg-users-drawer-stat-label">{t("users.colChains")}</span>
        <div className="wg-users-drawer-stat-val">
          {subscription.chains.length === 0 ? (
            <span className="wg-muted">{t("users.noChainsBound")}</span>
          ) : (
            <div className="wg-sub-chain-list">
              {subscription.chains.map((chain) => (
                <span key={chain.chain_id} className="wg-sub-chain-tag">
                  {chain.chain_label || chain.chain_name}
                </span>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function SubscriptionDrawerDeepLinks({
  subUrl,
  profileLabel
}: {
  subUrl: string;
  profileLabel: string;
}) {
  const { lang } = useI18n();
  const deepLinks = buildClientDeepLinks(subUrl, profileLabel);
  const enabled = deepLinks.some((d) => d.href !== null);
  return (
    <div className="wg-users-drawer-section">
      <span className="wg-users-drawer-section-label">
        {usersLabel(lang, "drawerDeepLinksLabel")}
      </span>
      <div className="wg-users-deeplinks">
        {deepLinks.map((link) =>
          link.href ? (
            <a key={link.id} className="wg-users-deeplink-btn" href={link.href}>
              <span>{link.name}</span>
              <span className="wg-users-deeplink-tag">{link.tag}</span>
            </a>
          ) : (
            <span
              key={link.id}
              className="wg-users-deeplink-btn is-disabled"
              aria-disabled="true"
            >
              <span>{link.name}</span>
              <span className="wg-users-deeplink-tag">{link.tag}</span>
            </span>
          )
        )}
      </div>
      {!enabled ? (
        <span className="wg-field-hint">
          {usersLabel(lang, "drawerDeepLinksDisabledHint")}
        </span>
      ) : null}
    </div>
  );
}

function SubscriptionDrawerFormats({
  subData,
  subTab,
  onTabChange,
  onCopy
}: {
  subData: UserSubscriptionDTO;
  subTab: SubFormatKey;
  onTabChange: (tab: SubFormatKey) => void;
  onCopy: (text: string, label: string) => void;
}) {
  const { t } = useI18n();
  const activeFormatUrl = subData.formats[subTab];
  const safeFormatHref = toSafeHttpUrl(activeFormatUrl);
  const formatTabs: Array<{ key: SubFormatKey; label: string }> = [
    { key: "vless", label: t("users.subFormatVless") },
    { key: "singbox", label: t("users.subFormatSingbox") },
    { key: "clash", label: t("users.subFormatClash") },
    { key: "html", label: t("users.subFormatHtml") },
    { key: "json", label: t("users.subFormatJson") }
  ];

  return (
    <div className="wg-users-drawer-section">
      <span className="wg-users-drawer-section-label">{t("users.subFormatsLabel")}</span>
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
      <div className="wg-users-drawer-url-row">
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
  );
}

function useDrawerDialogAccessibility(open: boolean, onClose: () => void) {
  const drawerRef = useRef<HTMLDivElement | null>(null);
  const onCloseRef = useRef(onClose);

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  useEffect(() => {
    if (!open || typeof window === "undefined") {
      return;
    }
    const previousActive =
      typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;
    if (
      drawerRef.current &&
      typeof document !== "undefined" &&
      !drawerRef.current.contains(document.activeElement)
    ) {
      drawerRef.current.focus();
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (!drawerRef.current || typeof document === "undefined") {
        return;
      }
      const topmost = isTopmostDialog(
        document.querySelectorAll('[role="dialog"]'),
        drawerRef.current
      );
      const active = document.activeElement as HTMLElement | null;
      handleModalKeyDown({
        event,
        dialog: drawerRef.current,
        topmost,
        getFocusables: () => (drawerRef.current ? getDrawerFocusables(drawerRef.current) : []),
        activeElement: active,
        dialogContainsActive: Boolean(active && drawerRef.current.contains(active)),
        onClose: () => onCloseRef.current(),
        focusTarget: (target) => target.focus()
      });
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      previousActive?.focus?.();
    };
  }, [open]);

  return { drawerRef, onCloseRef };
}

function SubscriptionDrawerBody({
  subscription,
  subData,
  loading,
  subTab,
  titleName,
  onTabChange,
  onCopy
}: {
  subscription: SubscriptionDTO;
  subData: UserSubscriptionDTO | null;
  loading: boolean;
  subTab: SubFormatKey;
  titleName: string;
  onTabChange: (tab: SubFormatKey) => void;
  onCopy: (text: string, label: string) => void;
}) {
  const { t, lang } = useI18n();
  const isRelativeSubUrl = Boolean(subData?.sub_url.startsWith("/"));
  const safeSubHref = toSafeHttpUrl(subData?.sub_url);

  return (
    <div className="wg-users-drawer-body">
      <SubscriptionDrawerStats subscription={subscription} />

      {loading ? (
        <div className="wg-empty">{t("common.loading")}</div>
      ) : subData ? (
        <>
          {isRelativeSubUrl ? (
            <div className="wg-banner wg-banner-warn" role="status">
              <div className="wg-banner-content">
                <AlertIcon size={16} />
                <span>{t("users.subRelativeUrlWarn")}</span>
              </div>
            </div>
          ) : null}

          <div className="wg-users-drawer-qr-card">
            <div className="wg-users-drawer-qr-frame">
              <SafeQrImage
                qrSvg={subData.qr_svg}
                alt={t("users.subQrAlt", { name: titleName })}
              />
            </div>
            <p className="wg-users-drawer-qr-hint">{usersLabel(lang, "drawerQrHint")}</p>
          </div>

          <div className="wg-users-drawer-section">
            <span className="wg-users-drawer-section-label">{t("users.subLinkLabel")}</span>
            <div className="wg-users-drawer-url-row">
              <input className="wg-input wg-mono" readOnly value={subData.sub_url} />
              <button
                type="button"
                className="wg-btn wg-btn-primary wg-btn-sm"
                onClick={() => onCopy(subData.sub_url, t("users.subLinkLabel"))}
              >
                <CopyIcon size={14} />
                {t("users.actionCopyUrl")}
              </button>
            </div>
            {safeSubHref ? (
              <div>
                <a
                  className="wg-btn wg-btn-sm"
                  href={safeSubHref}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <ExternalLinkIcon size={14} />
                  {usersLabel(lang, "drawerOpenSubPage")}
                </a>
              </div>
            ) : null}
          </div>

          <SubscriptionDrawerDeepLinks subUrl={subData.sub_url} profileLabel={titleName} />

          <SubscriptionDrawerFormats
            subData={subData}
            subTab={subTab}
            onTabChange={onTabChange}
            onCopy={onCopy}
          />
        </>
      ) : (
        <div className="wg-empty">{t("users.subNoData")}</div>
      )}
    </div>
  );
}

export function SubscriptionLinksModal({
  subscription,
  subData,
  loading,
  subTab,
  onTabChange,
  onCopy,
  onExtend,
  onEdit,
  onClose
}: {
  subscription: SubscriptionDTO | null;
  subData: UserSubscriptionDTO | null;
  loading: boolean;
  subTab: SubFormatKey;
  onTabChange: (tab: SubFormatKey) => void;
  onCopy: (text: string, label: string) => void;
  onExtend?: (sub: SubscriptionDTO) => void;
  onEdit?: (sub: SubscriptionDTO) => void;
  onClose: () => void;
}) {
  const { t, lang } = useI18n();
  const { drawerRef, onCloseRef } = useDrawerDialogAccessibility(
    subscription !== null,
    onClose
  );

  if (!subscription) {
    return null;
  }

  const titleName = `${subscription.username} · ${subscription.name}`;
  const drawerTitle = t("users.subModalTitle", { name: titleName });

  const drawerContent = (
    <div
      className="wg-users-drawer-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={drawerTitle}
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onCloseRef.current();
        }
      }}
    >
      <div ref={drawerRef} tabIndex={-1} className="wg-modal wg-users-drawer">
        <div className="wg-users-drawer-header">
          <div className="wg-users-drawer-title-group">
            <div className="wg-users-drawer-title-row">
              <h2 className="wg-users-drawer-title">{drawerTitle}</h2>
              <span
                className={`wg-badge wg-users-status-pill ${statusBadgeClass(subscription.status)}`}
              >
                <span className="wg-users-status-dot" aria-hidden="true" />
                {t(`users.status_${subscription.status}`)}
              </span>
            </div>
            <span className="wg-users-drawer-sub">
              {usersLabel(lang, "drawerXrayEmail")}: {subscription.xray_email}
            </span>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-icon wg-btn-ghost"
            onClick={() => onCloseRef.current()}
            aria-label={t("common.close")}
          >
            <CloseIcon size={16} />
          </button>
        </div>

        <SubscriptionDrawerBody
          subscription={subscription}
          subData={subData}
          loading={loading}
          subTab={subTab}
          titleName={titleName}
          onTabChange={onTabChange}
          onCopy={onCopy}
        />

        <div className="wg-users-drawer-footer">
          <div className="wg-btn-group">
            {onExtend ? (
              <button
                type="button"
                className="wg-btn wg-btn-sm"
                onClick={() => onExtend(subscription)}
              >
                {usersLabel(lang, "actionExtend")}
              </button>
            ) : null}
            {onEdit ? (
              <button
                type="button"
                className="wg-btn wg-btn-sm"
                onClick={() => onEdit(subscription)}
              >
                <EditIcon size={13} />
                {t("users.actionEdit")}
              </button>
            ) : null}
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => onCloseRef.current()}
          >
            {t("common.close")}
          </button>
        </div>
      </div>
    </div>
  );

  if (typeof document !== "undefined" && document.body) {
    return createPortal(drawerContent, document.body);
  }
  return drawerContent;
}
