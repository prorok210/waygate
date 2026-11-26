import type { FormEvent } from "react";
import type {
  SlotDTO,
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserDTO,
  UserStatus,
  UserSubscriptionDTO
} from "../api/types";
import { CopyIcon, ExternalLinkIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { SafeQrImage } from "../components/SafeQrImage";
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
    <select
      id={id}
      className="wg-select"
      value={value}
      onChange={(e) => onChange(e.target.value)}
    >
      {slotNumbers.map((num) => (
        <option key={num} value={String(num)}>
          {resolveEgressRouteLabel(num, slots, t)}
        </option>
      ))}
    </select>
  );
}

function InitialSubscriptionFields({
  form,
  slots,
  onChange
}: {
  form: UserAccountFormState;
  slots: SlotDTO[];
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
            value={form.subName}
            onChange={(e) => onChange({ ...form, subName: e.target.value })}
            placeholder="default"
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-user-init-sub-slot">{t("users.fieldEgressRoute")}</label>
          <EgressRouteSelect
            id="wg-user-init-sub-slot"
            value={form.assignedSlot}
            slots={slots}
            onChange={(assignedSlot) => onChange({ ...form, assignedSlot })}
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
          <select
            id="wg-user-init-sub-reset"
            className="wg-select"
            value={form.trafficResetStrategy}
            onChange={(e) =>
              onChange({
                ...form,
                trafficResetStrategy: e.target.value as TrafficResetStrategy
              })
            }
          >
            <option value="none">{t("users.cadence_none")}</option>
            <option value="day">{t("users.cadence_day")}</option>
            <option value="week">{t("users.cadence_week")}</option>
            <option value="month">{t("users.cadence_month")}</option>
          </select>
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
  saving,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: UserAccountFormState;
  slots: SlotDTO[];
  saving: boolean;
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
        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-u-username">{t("users.fieldUsername")}</label>
            <input
              id="wg-u-username"
              className="wg-input"
              required
              value={form.username}
              onChange={(e) => onChange({ ...form, username: e.target.value })}
              placeholder={t("users.fieldUsernamePlaceholder")}
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-u-status">{t("users.fieldStatus")}</label>
            <select
              id="wg-u-status"
              className="wg-select"
              value={form.status}
              onChange={(e) => onChange({ ...form, status: e.target.value as UserStatus })}
            >
              <option value="active">{t("users.status_active")}</option>
              <option value="disabled">{t("users.status_disabled")}</option>
            </select>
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
              <InitialSubscriptionFields form={form} slots={slots} onChange={onChange} />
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
          <select
            id="wg-sub-user"
            className="wg-select"
            required
            disabled={form.userLocked}
            value={form.userId}
            onChange={(e) => onChange({ ...form, userId: e.target.value })}
          >
            <option value="">{t("users.fieldSelectUser")}</option>
            {users.map((u) => (
              <option key={u.id} value={String(u.id)}>
                {u.display_name ? `${u.display_name} (@${u.username})` : u.username}
              </option>
            ))}
          </select>
        </div>
      ) : null}

      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-sub-name">{t("users.fieldDeviceName")}</label>
          <input
            id="wg-sub-name"
            className="wg-input"
            required
            value={form.name}
            onChange={(e) => onChange({ ...form, name: e.target.value })}
            placeholder={t("users.fieldDevicePlaceholder")}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sub-status">{t("users.fieldStatus")}</label>
          <select
            id="wg-sub-status"
            className="wg-select"
            value={form.status}
            onChange={(e) =>
              onChange({ ...form, status: e.target.value as SubscriptionStatus })
            }
          >
            <option value="active">{t("users.status_active")}</option>
            <option value="disabled">{t("users.status_disabled")}</option>
            <option value="expired">{t("users.status_expired")}</option>
            <option value="limited">{t("users.status_limited")}</option>
          </select>
        </div>
      </div>
    </>
  );
}

function SubscriptionFormFields({
  form,
  users,
  slots,
  isCreate,
  onChange
}: {
  form: SubscriptionFormState;
  users: UserDTO[];
  slots: SlotDTO[];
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
            onChange={(assignedSlot) => onChange({ ...form, assignedSlot })}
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
          <select
            id="wg-sub-reset"
            className="wg-select"
            value={form.trafficResetStrategy}
            onChange={(e) =>
              onChange({
                ...form,
                trafficResetStrategy: e.target.value as TrafficResetStrategy
              })
            }
          >
            <option value="none">{t("users.cadence_none")}</option>
            <option value="day">{t("users.cadence_day")}</option>
            <option value="week">{t("users.cadence_week")}</option>
            <option value="month">{t("users.cadence_month")}</option>
          </select>
        </div>
        <div className="wg-field">
          <label htmlFor="wg-sub-note">{t("users.fieldNote")}</label>
          <input
            id="wg-sub-note"
            className="wg-input"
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

      <label className="wg-checkbox">
        <input
          type="checkbox"
          checked={form.allowDirect}
          onChange={(e) => onChange({ ...form, allowDirect: e.target.checked })}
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
  saving,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: SubscriptionFormState;
  users: UserDTO[];
  slots: SlotDTO[];
  saving: boolean;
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
        <SubscriptionFormFields
          form={form}
          users={users}
          slots={slots}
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
