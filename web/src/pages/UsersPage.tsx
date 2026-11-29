import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import "../styles-users.css";
import type { WaygateApiClient } from "../api/client";
import type {
  ChainDTO,
  SubscriptionDTO,
  SubscriptionStatus,
  UserDTO,
  UserStatus,
  UserSubscriptionDTO
} from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { PlusIcon, RefreshIcon } from "../components/Icons";
import { useToast } from "../components/toastContext";
import { useSyncWarningToast } from "../hooks/useSyncWarningToast";
import { useI18n } from "../i18n";
import { addDaysISO, copyTextToClipboard } from "../utils/format";
import {
  buildCreateUserPayload,
  buildPatchUserPayload,
  buildSubscriptionCreatePayload,
  buildSubscriptionPatchPayload,
  emptySubscriptionForm,
  emptyUserAccountForm,
  filterUsersAndSubscriptions,
  subscriptionToFormState,
  userAccountToFormState,
  usersLabel,
  type SubFormatKey,
  type SubscriptionFormState,
  type UserAccountFormState,
  type UsersViewMode
} from "./usersHelpers";
import {
  ExtendSubscriptionModal,
  SubscriptionFormModal,
  SubscriptionLinksModal,
  UserAccountModal
} from "./UsersModals";
import {
  AllSubscriptionsTable,
  UsersByUserTable,
  UsersFilterBar,
  UsersKpiStrip
} from "./UsersSections";

interface UsersPageProps {
  api: WaygateApiClient;
  initialUsers?: UserDTO[];
  initialSubscriptions?: SubscriptionDTO[];
  initialChains?: ChainDTO[];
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
  const toast = useToast();
  const { api, initialUsers, initialSubscriptions, initialChains } = props;
  const [users, setUsers] = useState<UserDTO[]>(initialUsers ?? []);
  const [subscriptions, setSubscriptions] = useState<SubscriptionDTO[]>(
    initialSubscriptions ?? []
  );
  const [chains, setChains] = useState<ChainDTO[]>(initialChains ?? []);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [loading, setLoading] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    toast.dismiss("users-load");
    try {
      const [usersRes, subsRes, chainsRes] = await Promise.all([
        api.listUsers(),
        api.listSubscriptions(),
        api.listChains()
      ]);
      setUsers(usersRes.items);
      setSubscriptions(subsRes.items);
      setChains(chainsRes.items);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("users.loadError"), {
        id: "users-load"
      });
    } finally {
      setLoading(false);
    }
  }, [api, t, toast]);

  useEffect(() => {
    if (initialUsers || initialSubscriptions) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const [usersRes, subsRes, chainsRes] = await Promise.all([
          api.listUsers(),
          api.listSubscriptions(),
          api.listChains()
        ]);
        if (!cancelled) {
          setUsers(usersRes.items);
          setSubscriptions(subsRes.items);
          setChains(chainsRes.items);
          toast.dismiss("users-load");
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("users.loadError"), {
            id: "users-load"
          });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialSubscriptions, initialUsers, t, toast]);

  const { filteredSubscriptions, subsByUserId, filteredUsers } = useMemo(
    () => filterUsersAndSubscriptions(users, subscriptions, search, statusFilter),
    [search, statusFilter, subscriptions, users]
  );

  return {
    users,
    subscriptions,
    chains,
    search,
    setSearch,
    statusFilter,
    setStatusFilter,
    loading,
    loadAll,
    filteredSubscriptions,
    subsByUserId,
    filteredUsers
  };
}

function useSubscriptionLinksModal(
  api: WaygateApiClient,
  subscriptions: SubscriptionDTO[],
  initialLinksModal?: UsersPageProps["initialLinksModal"]
) {
  const { t } = useI18n();
  const toast = useToast();
  const [linksModalSub, setLinksModalSub] = useState<SubscriptionDTO | null>(
    initialLinksModal?.subscription ?? null
  );
  const [linksData, setLinksData] = useState<UserSubscriptionDTO | null>(
    initialLinksModal?.data ?? null
  );
  const [linksLoading, setLinksLoading] = useState(false);
  const [linksTab, setLinksTab] = useState<SubFormatKey>("vless");

  const activeLinksSub = useMemo(() => {
    if (!linksModalSub) {
      return null;
    }
    return subscriptions.find((s) => s.id === linksModalSub.id) ?? linksModalSub;
  }, [linksModalSub, subscriptions]);

  async function handleOpenLinks(sub: SubscriptionDTO) {
    setLinksModalSub(sub);
    setLinksData(null);
    setLinksTab("vless");
    setLinksLoading(true);
    try {
      setLinksData(await api.getSubscriptionLinks(sub.id));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("users.subLoadError"));
    } finally {
      setLinksLoading(false);
    }
  }

  return {
    linksModalSub: activeLinksSub,
    setLinksModalSub,
    linksData,
    setLinksData,
    linksLoading,
    linksTab,
    setLinksTab,
    handleOpenLinks
  };
}

type PendingUsersDelete =
  { kind: "user"; user: UserDTO } | { kind: "sub"; sub: SubscriptionDTO };

function useExtendSubscriptionModal(api: WaygateApiClient, loadAll: () => Promise<void>) {
  const { t, lang } = useI18n();
  const toast = useToast();
  const [extendTarget, setExtendTarget] = useState<SubscriptionDTO | null>(null);
  const [extendDays, setExtendDays] = useState("30");
  const [extending, setExtending] = useState(false);
  const [extendError, setExtendError] = useState<string | null>(null);

  function openExtendModal(sub: SubscriptionDTO) {
    setExtendTarget(sub);
    setExtendDays("30");
    setExtendError(null);
  }

  async function handleSubmitExtend(event: FormEvent) {
    event.preventDefault();
    if (!extendTarget) {
      return;
    }
    const days = Number(extendDays);
    if (!Number.isInteger(days) || days <= 0 || days > 3650) {
      return;
    }
    setExtending(true);
    setExtendError(null);
    try {
      await api.updateSubscription(extendTarget.id, {
        expire_at: addDaysISO(extendTarget.expire_at, days),
        status: extendTarget.status === "expired" ? "active" : extendTarget.status
      });
      toast.success(
        days === 30
          ? t("users.subExtended", { name: extendTarget.name })
          : usersLabel(lang, "subExtendedDays", { name: extendTarget.name, days })
      );
      setExtendTarget(null);
      await loadAll();
    } catch (err) {
      setExtendError(err instanceof Error ? err.message : t("users.extendError"));
    } finally {
      setExtending(false);
    }
  }

  return {
    extendTarget,
    setExtendTarget,
    extendDays,
    setExtendDays,
    extending,
    extendError,
    setExtendError,
    openExtendModal,
    handleSubmitExtend
  };
}

function useUsersActionHandlers(
  api: WaygateApiClient,
  loadAll: () => Promise<void>,
  onOpenUserModal: (form: UserAccountFormState) => void,
  onOpenSubModal: (form: SubscriptionFormState) => void,
  onOpenLinks: (sub: SubscriptionDTO) => Promise<void>,
  onOpenExtend: (sub: SubscriptionDTO) => void,
  onRequestDelete: (target: PendingUsersDelete) => void,
  setDeleting: (busy: boolean) => void
) {
  const { t } = useI18n();
  const toast = useToast();

  async function runAction(action: () => Promise<unknown>, okMsg: string, errMsg: string) {
    try {
      await action();
      toast.success(okMsg);
      await loadAll();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : errMsg);
    }
  }

  async function executeDeleteTarget(target: PendingUsersDelete) {
    setDeleting(true);
    try {
      if (target.kind === "user") {
        await runAction(
          () => api.deleteUser(target.user.id),
          t("users.userDeleted", { name: target.user.username }),
          t("users.deleteError")
        );
      } else {
        await runAction(
          () => api.deleteSubscription(target.sub.id),
          t("users.subDeleted", { name: target.sub.name }),
          t("users.deleteError")
        );
      }
    } finally {
      setDeleting(false);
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
    onDeleteUser: (user: UserDTO) => onRequestDelete({ kind: "user", user })
  };

  const subHandlers = {
    onOpenLinks: (sub: SubscriptionDTO) => void onOpenLinks(sub),
    onCopyUrl: (url: string, label: string) =>
      void copyTextToClipboard(url).then((ok) =>
        ok
          ? toast.success(t("common.copied", { label }))
          : toast.warning(t("common.copyFailed"))
      ),
    onEditSub: (sub: SubscriptionDTO) => onOpenSubModal(subscriptionToFormState(sub)),
    onExtendSub: (sub: SubscriptionDTO) => onOpenExtend(sub),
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
    onDeleteSub: (sub: SubscriptionDTO) => onRequestDelete({ kind: "sub", sub })
  };

  return { userHandlers, subHandlers, executeDeleteTarget };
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
    <div className="wg-users-card-head">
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
  initialUserModalOpen?: boolean,
  initialEditingSub?: SubscriptionDTO | null
) {
  const { t } = useI18n();
  const toast = useToast();
  const [userModalOpen, setUserModalOpen] = useState(Boolean(initialUserModalOpen));
  const [userForm, setUserForm] = useState<UserAccountFormState>(emptyUserAccountForm());
  const [userModalError, setUserModalError] = useState<string | null>(null);
  const [subModalOpen, setSubModalOpen] = useState(Boolean(initialEditingSub));
  const [subForm, setSubForm] = useState<SubscriptionFormState>(
    initialEditingSub ? subscriptionToFormState(initialEditingSub) : emptySubscriptionForm()
  );
  const [subModalError, setSubModalError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function handleSubmitUser(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setUserModalError(null);
    try {
      if (userForm.id === null) {
        const created = await api.createUser(buildCreateUserPayload(userForm));
        toast.success(t("users.userCreated", { name: created.username }));
      } else {
        const updated = await api.updateUser(userForm.id, buildPatchUserPayload(userForm));
        toast.success(t("users.userUpdated", { name: updated.username }));
      }
      setUserModalOpen(false);
      await loadAll();
    } catch (err) {
      setUserModalError(err instanceof Error ? err.message : t("users.userSaveError"));
    } finally {
      setSaving(false);
    }
  }

  async function handleSubmitSub(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setSubModalError(null);
    try {
      if (subForm.id === null) {
        const created = await api.createSubscription(buildSubscriptionCreatePayload(subForm));
        toast.success(t("users.subCreated", { name: created.name }));
      } else {
        const updated = await api.updateSubscription(
          subForm.id,
          buildSubscriptionPatchPayload(subForm)
        );
        toast.success(t("users.subUpdated", { name: updated.name }));
      }
      setSubModalOpen(false);
      await loadAll();
    } catch (err) {
      setSubModalError(err instanceof Error ? err.message : t("users.subSaveError"));
    } finally {
      setSaving(false);
    }
  }

  return {
    userModalOpen,
    setUserModalOpen,
    userForm,
    setUserForm,
    userModalError,
    setUserModalError,
    subModalOpen,
    setSubModalOpen,
    subForm,
    setSubForm,
    subModalError,
    setSubModalError,
    saving,
    handleSubmitUser,
    handleSubmitSub
  };
}

export function UsersPage(props: UsersPageProps) {
  const { t } = useI18n();
  const [pendingDelete, setPendingDelete] = useState<PendingUsersDelete | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [viewMode, setViewMode] = useState<UsersViewMode>(props.initialViewMode ?? "by-user");
  const [expandedUserIds, setExpandedUserIds] = useState<Set<number>>(
    () => new Set(props.initialExpandedUserIds ?? [])
  );
  const data = useUsersData(props);

  useSyncWarningToast(props.api);

  const forms = useUserAndSubForms(
    props.api,
    data.loadAll,
    props.initialUserModalOpen,
    props.initialEditingSub
  );
  const linksModal = useSubscriptionLinksModal(
    props.api,
    data.subscriptions,
    props.initialLinksModal
  );
  const extendModal = useExtendSubscriptionModal(props.api, data.loadAll);
  const handlers = useUsersActionHandlers(
    props.api,
    data.loadAll,
    (form) => {
      forms.setUserForm(form);
      forms.setUserModalError(null);
      forms.setUserModalOpen(true);
    },
    (form) => {
      forms.setSubForm(form);
      forms.setSubModalError(null);
      forms.setSubModalOpen(true);
    },
    linksModal.handleOpenLinks,
    extendModal.openExtendModal,
    setPendingDelete,
    setDeleting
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
    <>
      <UsersPageBody
        viewMode={viewMode}
        expandedUserIds={expandedUserIds}
        data={data}
        forms={forms}
        linksModal={linksModal}
        extendModal={extendModal}
        handlers={handlers}
        onViewModeChange={setViewMode}
        onToggleExpand={handleToggleExpand}
      />
      <ConfirmModal
        open={pendingDelete !== null}
        title={
          pendingDelete?.kind === "user"
            ? t("users.deleteUserConfirmTitle")
            : t("users.deleteSubConfirmTitle")
        }
        message={
          pendingDelete?.kind === "user"
            ? t("users.deleteUserConfirmMessage", { name: pendingDelete.user.username })
            : pendingDelete?.kind === "sub"
              ? t("users.deleteSubConfirmMessage", {
                  name: pendingDelete.sub.name,
                  username: pendingDelete.sub.username
                })
              : ""
        }
        busy={deleting}
        onClose={() => setPendingDelete(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDelete,
            () => setPendingDelete(null),
            handlers.executeDeleteTarget
          )
        }
      />
    </>
  );
}

function UsersPageBody({
  viewMode,
  expandedUserIds,
  data,
  forms,
  linksModal,
  extendModal,
  handlers,
  onViewModeChange,
  onToggleExpand
}: {
  viewMode: UsersViewMode;
  expandedUserIds: Set<number>;
  data: ReturnType<typeof useUsersData>;
  forms: ReturnType<typeof useUserAndSubForms>;
  linksModal: ReturnType<typeof useSubscriptionLinksModal>;
  extendModal: ReturnType<typeof useExtendSubscriptionModal>;
  handlers: ReturnType<typeof useUsersActionHandlers>;
  onViewModeChange: (mode: UsersViewMode) => void;
  onToggleExpand: (userId: number) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const selectedSubId = linksModal.linksModalSub?.id ?? null;

  return (
    <div className="wg-users-page">
      <UsersKpiStrip users={data.users} subscriptions={data.subscriptions} />

      <section className="wg-users-card" aria-label={t("users.title")}>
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
            forms.setSubModalError(null);
            forms.setSubModalOpen(true);
          }}
          onNewUser={() => {
            forms.setUserForm(emptyUserAccountForm());
            forms.setUserModalError(null);
            forms.setUserModalOpen(true);
          }}
        />
        <UsersFilterBar
          search={data.search}
          statusFilter={data.statusFilter}
          onSearchChange={data.setSearch}
          onStatusChange={data.setStatusFilter}
        />
        {viewMode === "by-user" ? (
          <UsersByUserTable
            users={data.filteredUsers}
            subsByUserId={data.subsByUserId}
            expandedUserIds={expandedUserIds}
            selectedSubscriptionId={selectedSubId}
            onToggleExpand={onToggleExpand}
            userHandlers={handlers.userHandlers}
            subHandlers={handlers.subHandlers}
          />
        ) : (
          <AllSubscriptionsTable
            subscriptions={data.filteredSubscriptions}
            selectedSubscriptionId={selectedSubId}
            handlers={handlers.subHandlers}
          />
        )}
      </section>

      <UserAccountModal
        open={forms.userModalOpen}
        form={forms.userForm}
        chains={data.chains}
        saving={forms.saving}
        modalError={forms.userModalError}
        onChange={forms.setUserForm}
        onClose={() => {
          forms.setUserModalError(null);
          forms.setUserModalOpen(false);
        }}
        onSubmit={(e) => void forms.handleSubmitUser(e)}
      />
      <SubscriptionFormModal
        open={forms.subModalOpen}
        form={forms.subForm}
        users={data.users}
        chains={data.chains}
        saving={forms.saving}
        modalError={forms.subModalError}
        onChange={forms.setSubForm}
        onClose={() => {
          forms.setSubModalError(null);
          forms.setSubModalOpen(false);
        }}
        onSubmit={(e) => void forms.handleSubmitSub(e)}
      />
      <ExtendSubscriptionModal
        subscription={extendModal.extendTarget}
        days={extendModal.extendDays}
        saving={extendModal.extending}
        modalError={extendModal.extendError}
        onDaysChange={extendModal.setExtendDays}
        onClose={() => {
          extendModal.setExtendError(null);
          extendModal.setExtendTarget(null);
        }}
        onSubmit={(e) => void extendModal.handleSubmitExtend(e)}
      />
      <SubscriptionLinksModal
        subscription={linksModal.linksModalSub}
        subData={linksModal.linksData}
        loading={linksModal.linksLoading}
        subTab={linksModal.linksTab}
        onTabChange={linksModal.setLinksTab}
        onCopy={(text, label) =>
          void copyTextToClipboard(text).then((ok) =>
            ok
              ? toast.success(t("common.copied", { label }))
              : toast.warning(t("common.copyFailed"))
          )
        }
        onExtend={(sub) => extendModal.openExtendModal(sub)}
        onEdit={(sub) => handlers.subHandlers.onEditSub(sub)}
        onClose={() => {
          linksModal.setLinksModalSub(null);
          linksModal.setLinksData(null);
        }}
      />
    </div>
  );
}
