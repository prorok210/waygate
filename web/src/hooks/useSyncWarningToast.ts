import { useEffect } from "react";
import type { WaygateApiClient } from "../api/client";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";

export function useSyncWarningToast(api: WaygateApiClient): void {
  const { t } = useI18n();
  const toast = useToast();

  useEffect(() => {
    return api.registerSyncWarningHandler((warning) => {
      toast.warning(t("users.syncWarningBanner", { detail: warning }), {
        id: "sync-warning"
      });
    });
  }, [api, t, toast]);
}
