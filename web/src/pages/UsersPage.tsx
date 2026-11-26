import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  SlotDTO,
  SubscriptionDTO,
  SubscriptionStatus,
  UserDTO,
  UserStatus,
  UserSubscriptionDTO
} from "../api/types";
import { PlusIcon, RefreshIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { useI18n } from "../i18n";
import { addDaysISO, copyTextToClipboard } from "../utils/format";
import {
  buildCreateUserPayload,
  buildPatchUserPayload,
  buildSubscriptionCreatePayload,
  buildSubscriptionPatchPayload,
  emptySubscriptionForm,
  emptyUserAccountForm,
  subscriptionToFormState,
  userAccountToFormState,
  type SubFormatKey,
  type SubscriptionFormState,
  type UserAccountFormState,
  type UsersViewMode
} from "./usersHelpers";
import {
  SubscriptionFormModal,
  SubscriptionLinksModal,
  UserAccountModal
} from "./UsersModals";
import { AllSubscriptionsTable, UsersByUserTable, UsersFilterBar } from "./UsersSections";

interface UsersPageProps {
  api: WaygateApiClient;
  initialUsers?: UserDTO[];
  initialSubscriptions?: SubscriptionDTO[];
  initialSlots?: SlotDTO[];
  initialViewMode?: UsersViewMode;
  initialExpandedUserIds?: number[];
  initialLinksModal?: {
    subscription: SubscriptionDTO;
    data: UserSubscriptionDTO;
  } | null;
  initialEditingSub?: SubscriptionDTO | null;
  initialUserModalOpen?: boolean;
}

function useUsersData(props: UsersPageProps) {
  const { t } = useI18n();
  const { api, initialUsers, initialSubscriptions, initialSlots } = props;
  const [users, setUsers] = useState<UserDTO[]>(initialUsers ?? []);
  const [subscriptions, setSubscriptions] = useState<SubscriptionDTO[]>(
    initialSubscriptions ?? []
  );
  const [slots, setSlots] = useState<SlotDTO[]>(initialSlots ?? []);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [slotFilter, setSlotFilter] = useState<string>("all");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [usersRes, subsRes, slotsRes] = await Promise.all([
        api.listUsers(),
        api.listSubscriptions(),
        api.listSlots()
      ]);
      setUsers(usersRes.items);
      setSubscriptions(subsRes.items);
      setSlots(slotsRes.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("users.loadError"));
    } finally {
      setLoading(false);
    }
  }, [api, t]);

  useEffect(() => {
    if (initialUsers || initialSubscriptions) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [usersRes, subsRes, slotsRes] = await Promise.all([
          api.listUsers(),
          api.listSubscriptions(),
          api.listSlots()
        ]);
        if (!cancelled) {
          setUsers(usersRes.items);
          setSubscriptions(subsRes.items);
          setSlots(slotsRes.items);
          setError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : t("users.loadError"));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialSubscriptions, initialUsers, t]);

  const availableSlots = useMemo(() => {
    const set = new Set<number>([0]);
    for (const s of slots) {
      set.add(s.slot);
    }
    for (const sub of subscriptions) {
      set.add(sub.assigned_slot);
    }
    return Array.from(set).sort((a, b) => a - b);
  }, [slots, subscriptions]);

  const filteredSubscriptions = useMemo(() => {
    const q = search.trim().toLowerCase();
    return subscriptions.filter((sub) => {
      if (statusFilter !== "all" && sub.status !== statusFilter) {
        return false;
      }
      if (slotFilter !== "all" && String(sub.assigned_slot) !== slotFilter) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        sub.name.toLowerCase().includes(q) ||
        sub.username.toLowerCase().includes(q) ||
        sub.user_display_name.toLowerCase().includes(q) ||
        sub.note.toLowerCase().includes(q)
      );
    });
  }, [search, slotFilter, statusFilter, subscriptions]);

  const subsByUserId = useMemo(() => {
    const map = new Map<number, SubscriptionDTO[]>();
    for (const sub of filteredSubscriptions) {
      const list = map.get(sub.user_id) ?? [];
      list.push(sub);
      map.set(sub.user_id, list);
    }
    return map;
  }, [filteredSubscriptions]);

  const filteredUsers = useMemo(() => {
    const q = search.trim().toLowerCase();
    return users.filter((u) => {
      const hasMatchingSubs = (subsByUserId.get(u.id)?.length ?? 0) > 0;
      if (slotFilter !== "all" && !hasMatchingSubs) {
        return false;
      }
      if (statusFilter !== "all" && u.status !== statusFilter && !hasMatchingSubs) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        u.username.toLowerCase().includes(q) ||
        u.display_name.toLowerCase().includes(q) ||
        u.telegram_id.toLowerCase().includes(q) ||
        u.note.toLowerCase().includes(q) ||
        hasMatchingSubs
      );
    });
  }, [search, slotFilter, statusFilter, subsByUserId, users]);

  return {
    users,
    subscriptions,
    slots,
    search,
    setSearch,
    statusFilter,
    setStatusFilter,
    slotFilter,
    setSlotFilter,
    loading,
    error,
    setError,
    loadAll,
    availableSlots,
    filteredSubscriptions,
    subsByUserId,
    filteredUsers
  };
}

function useSubscriptionLinksModal(
  api: WaygateApiClient,
  setError: (msg: string | null) => void,
  initialLinksModal?: UsersPageProps["initialLinksModal"]
) {
  const { t } = useI18n();
  const [linksModalSub, setLinksModalSub] = useState<SubscriptionDTO | null>(
    initialLinksModal?.subscription ?? null
  );
  const [linksData, setLinksData] = useState<UserSubscriptionDTO | null>(
    initialLinksModal?.data ?? null
  );
  const [linksLoading, setLinksLoading] = useState(false);
  const [linksTab, setLinksTab] = useState<SubFormatKey>("vless");

  async function handleOpenLinks(sub: SubscriptionDTO) {
    setLinksModalSub(sub);
    setLinksData(null);
    setLinksTab("vless");
    setLinksLoading(true);
    setError(null);
    try {
      setLinksData(await api.getSubscriptionLinks(sub.id));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("users.subLoadError"));
    } finally {
      setLinksLoading(false);
    }
  }

  return {
    linksModalSub,
    setLinksModalSub,
    linksData,
    setLinksData,
    linksLoading,
    linksTab,
    setLinksTab,
    handleOpenLinks
  };
}

function useUsersActionHandlers(
  api: WaygateApiClient,
  loadAll: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void,
  onOpenUserModal: (form: UserAccountFormState) => void,
  onOpenSubModal: (form: SubscriptionFormState) => void,
  onOpenLinks: (sub: SubscriptionDTO) => Promise<void>
) {
  const { t } = useI18n();

  async function runAction(action: () => Promise<unknown>, okMsg: string, errMsg: string) {
    setError(null);
    try {
      await action();
      setNotice(okMsg);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : errMsg);
    }
  }

  const userHandlers = {
    onAddSubForUser: (user: UserDTO) => onOpenSubModal(emptySubscriptionForm(user.id)),
    onEditUser: (user: UserDTO) => onOpenUserModal(userAccountToFormState(user)),
    onToggleUserStatus: (user: UserDTO) => {
      const nextStatus: UserStatus = user.status === "disabled" ? "active" : "disabled";
      void runAction(
        () => api.updateUser(user.id, { status: nextStatus }),
        t("users.userToggled", {
          name: user.username,
          state: nextStatus === "active" ? t("common.enabled") : t("common.disabled")
        }),
        t("users.toggleError")
      );
    },
    onDeleteUser: (user: UserDTO) =>
      void runAction(
        () => api.deleteUser(user.id),
        t("users.userDeleted", { name: user.username }),
        t("users.deleteError")
      )
  };

  const subHandlers = {
    onOpenLinks: (sub: SubscriptionDTO) => void onOpenLinks(sub),
    onCopyUrl: (url: string, label: string) =>
      void copyTextToClipboard(url).then((ok) =>
        setNotice(ok ? t("common.copied", { label }) : t("common.copyFailed"))
      ),
    onEditSub: (sub: SubscriptionDTO) => onOpenSubModal(subscriptionToFormState(sub)),
    onExtend30d: (sub: SubscriptionDTO) =>
      void runAction(
        () =>
          api.updateSubscription(sub.id, {
            expire_at: addDaysISO(sub.expire_at, 30),
            status: sub.status === "expired" ? "active" : sub.status
          }),
        t("users.subExtended", { name: sub.name }),
        t("users.extendError")
      ),
    onResetTraffic: (sub: SubscriptionDTO) =>
      void runAction(
        () =>
          api.updateSubscription(sub.id, {
            reset_traffic: true,
            status: sub.status === "limited" ? "active" : sub.status
          }),
        t("users.subTrafficReset", { name: sub.name }),
        t("users.resetError")
      ),
    onToggleSubStatus: (sub: SubscriptionDTO) => {
      const nextStatus: SubscriptionStatus = sub.status === "disabled" ? "active" : "disabled";
      void runAction(
        () => api.updateSubscription(sub.id, { status: nextStatus }),
        t("users.subToggled", {
          name: sub.name,
          state: nextStatus === "active" ? t("common.enabled") : t("common.disabled")
        }),
        t("users.toggleError")
      );
    },
    onRotateToken: (sub: SubscriptionDTO) =>
      void runAction(
        () => api.rotateSubscriptionToken(sub.id),
        t("users.subTokenRotated", { name: sub.name }),
        t("users.rotateError")
      ),
    onDeleteSub: (sub: SubscriptionDTO) =>
      void runAction(
        () => api.deleteSubscription(sub.id),
        t("users.subDeleted", { name: sub.name }),
        t("users.deleteError")
      )
  };

  return { userHandlers, subHandlers };
}

function UsersHeaderBar({
  shownCount,
  totalCount,
  viewMode,
  loading,
  onViewModeChange,
  onRefresh,
  onNewSub,
  onNewUser
}: {
  shownCount: number;
  totalCount: number;
  viewMode: UsersViewMode;
  loading: boolean;
  onViewModeChange: (mode: UsersViewMode) => void;
  onRefresh: () => void;
  onNewSub: () => void;
  onNewUser: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-card-header">
      <div>
        <h2 className="wg-card-title">{t("users.title")}</h2>
        <p className="wg-card-subtitle">
          {t("users.subtitle", { shown: shownCount, total: totalCount })}
        </p>
      </div>
      <div className="wg-btn-group">
        <div className="wg-segmented" role="group" aria-label={t("users.viewModeLabel")}>
          <button
            type="button"
            className={viewMode === "by-user" ? "is-active" : ""}
            aria-pressed={viewMode === "by-user"}
            onClick={() => onViewModeChange("by-user")}
          >
            {t("users.viewByUser")}
          </button>
          <button
            type="button"
            className={viewMode === "all-subscriptions" ? "is-active" : ""}
            aria-pressed={viewMode === "all-subscriptions"}
            onClick={() => onViewModeChange("all-subscriptions")}
          >
            {t("users.viewAllSubs")}
          </button>
        </div>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={loading}
          onClick={onRefresh}
        >
          <RefreshIcon size={14} />
          {t("common.refresh")}
        </button>
        <button type="button" className="wg-btn wg-btn-sm" onClick={onNewSub}>
          <PlusIcon size={14} />
          {t("users.createSubscription")}
        </button>
        <button type="button" className="wg-btn wg-btn-primary wg-btn-sm" onClick={onNewUser}>
          <PlusIcon size={14} />
          {t("users.createUser")}
        </button>
      </div>
    </div>
  );
}

function useUserAndSubForms(
  api: WaygateApiClient,
  loadAll: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void,
  initialUserModalOpen?: boolean,
  initialEditingSub?: SubscriptionDTO | null
) {
  const { t } = useI18n();
  const [userModalOpen, setUserModalOpen] = useState(Boolean(initialUserModalOpen));
  const [userForm, setUserForm] = useState<UserAccountFormState>(emptyUserAccountForm());
  const [subModalOpen, setSubModalOpen] = useState(Boolean(initialEditingSub));
  const [subForm, setSubForm] = useState<SubscriptionFormState>(
    initialEditingSub ? subscriptionToFormState(initialEditingSub) : emptySubscriptionForm()
  );
  const [saving, setSaving] = useState(false);

  async function handleSubmitUser(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    try {
      if (userForm.id === null) {
        const created = await api.createUser(buildCreateUserPayload(userForm));
        setNotice(t("users.userCreated", { name: created.username }));
      } else {
        const updated = await api.updateUser(userForm.id, buildPatchUserPayload(userForm));
        setNotice(t("users.userUpdated", { name: updated.username }));
      }
      setUserModalOpen(false);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("users.userSaveError"));
    } finally {
      setSaving(false);
    }
  }

  async function handleSubmitSub(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    try {
      if (subForm.id === null) {
        const created = await api.createSubscription(buildSubscriptionCreatePayload(subForm));
        setNotice(t("users.subCreated", { name: created.name }));
      } else {
        const updated = await api.updateSubscription(
          subForm.id,
          buildSubscriptionPatchPayload(subForm)
        );
        setNotice(t("users.subUpdated", { name: updated.name }));
      }
      setSubModalOpen(false);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("users.subSaveError"));
    } finally {
      setSaving(false);
    }
  }

  return {
    userModalOpen,
    setUserModalOpen,
    userForm,
    setUserForm,
    subModalOpen,
    setSubModalOpen,
    subForm,
    setSubForm,
    saving,
    handleSubmitUser,
    handleSubmitSub
  };
}

export function UsersPage(props: UsersPageProps) {
  const [notice, setNotice] = useState<string | null>(null);
  const [viewMode, setViewMode] = useState<UsersViewMode>(props.initialViewMode ?? "by-user");
  const [expandedUserIds, setExpandedUserIds] = useState<Set<number>>(
    () => new Set(props.initialExpandedUserIds ?? [])
  );
  const data = useUsersData(props);
  const forms = useUserAndSubForms(
    props.api,
    data.loadAll,
    data.setError,
    setNotice,
    props.initialUserModalOpen,
    props.initialEditingSub
  );
  const linksModal = useSubscriptionLinksModal(
    props.api,
    data.setError,
    props.initialLinksModal
  );
  const handlers = useUsersActionHandlers(
    props.api,
    data.loadAll,
    data.setError,
    setNotice,
    (form) => {
      forms.setUserForm(form);
      forms.setUserModalOpen(true);
    },
    (form) => {
      forms.setSubForm(form);
      forms.setSubModalOpen(true);
    },
    linksModal.handleOpenLinks
  );

  function handleToggleExpand(userId: number) {
    setExpandedUserIds((prev) => {
      const next = new Set(prev);
      if (next.has(userId)) {
        next.delete(userId);
      } else {
        next.add(userId);
      }
      return next;
    });
  }

  return (
    <UsersPageBody
      viewMode={viewMode}
      expandedUserIds={expandedUserIds}
      notice={notice}
      data={data}
      forms={forms}
      linksModal={linksModal}
      handlers={handlers}
      onViewModeChange={setViewMode}
      onToggleExpand={handleToggleExpand}
      onClearNotice={() => setNotice(null)}
      onSetNotice={setNotice}
    />
  );
}

function UsersPageBody({
  viewMode,
  expandedUserIds,
  notice,
  data,
  forms,
  linksModal,
  handlers,
  onViewModeChange,
  onToggleExpand,
  onClearNotice,
  onSetNotice
}: {
  viewMode: UsersViewMode;
  expandedUserIds: Set<number>;
  notice: string | null;
  data: ReturnType<typeof useUsersData>;
  forms: ReturnType<typeof useUserAndSubForms>;
  linksModal: ReturnType<typeof useSubscriptionLinksModal>;
  handlers: ReturnType<typeof useUsersActionHandlers>;
  onViewModeChange: (mode: UsersViewMode) => void;
  onToggleExpand: (userId: number) => void;
  onClearNotice: () => void;
  onSetNotice: (msg: string | null) => void;
}) {
  const { t } = useI18n();
  return (
    <>
      <StatusBanners
        error={data.error}
        notice={notice}
        onDismissError={() => data.setError(null)}
        onDismissNotice={onClearNotice}
      />

      <section className="wg-card" aria-label={t("users.title")}>
        <UsersHeaderBar
          shownCount={
            viewMode === "by-user"
              ? data.filteredUsers.length
              : data.filteredSubscriptions.length
          }
          totalCount={viewMode === "by-user" ? data.users.length : data.subscriptions.length}
          viewMode={viewMode}
          loading={data.loading}
          onViewModeChange={onViewModeChange}
          onRefresh={() => void data.loadAll()}
          onNewSub={() => {
            forms.setSubForm(emptySubscriptionForm());
            forms.setSubModalOpen(true);
          }}
          onNewUser={() => {
            forms.setUserForm(emptyUserAccountForm());
            forms.setUserModalOpen(true);
          }}
        />
        <UsersFilterBar
          search={data.search}
          statusFilter={data.statusFilter}
          slotFilter={data.slotFilter}
          availableSlots={data.availableSlots}
          slots={data.slots}
          onSearchChange={data.setSearch}
          onStatusChange={data.setStatusFilter}
          onSlotChange={data.setSlotFilter}
        />
        {viewMode === "by-user" ? (
          <UsersByUserTable
            users={data.filteredUsers}
            subsByUserId={data.subsByUserId}
            expandedUserIds={expandedUserIds}
            slots={data.slots}
            onToggleExpand={onToggleExpand}
            userHandlers={handlers.userHandlers}
            subHandlers={handlers.subHandlers}
          />
        ) : (
          <AllSubscriptionsTable
            subscriptions={data.filteredSubscriptions}
            slots={data.slots}
            handlers={handlers.subHandlers}
          />
        )}
      </section>

      <UserAccountModal
        open={forms.userModalOpen}
        form={forms.userForm}
        slots={data.slots}
        saving={forms.saving}
        onChange={forms.setUserForm}
        onClose={() => forms.setUserModalOpen(false)}
        onSubmit={(e) => void forms.handleSubmitUser(e)}
      />
      <SubscriptionFormModal
        open={forms.subModalOpen}
        form={forms.subForm}
        users={data.users}
        slots={data.slots}
        saving={forms.saving}
        onChange={forms.setSubForm}
        onClose={() => forms.setSubModalOpen(false)}
        onSubmit={(e) => void forms.handleSubmitSub(e)}
      />
      <SubscriptionLinksModal
        subscription={linksModal.linksModalSub}
        subData={linksModal.linksData}
        loading={linksModal.linksLoading}
        subTab={linksModal.linksTab}
        onTabChange={linksModal.setLinksTab}
        onCopy={(text, label) =>
          void copyTextToClipboard(text).then((ok) =>
            onSetNotice(ok ? t("common.copied", { label }) : t("common.copyFailed"))
          )
        }
        onClose={() => {
          linksModal.setLinksModalSub(null);
          linksModal.setLinksData(null);
        }}
      />
    </>
  );
}
