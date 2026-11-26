import { useI18n } from "../i18n";

interface StatusBannersProps {
  error: string | null;
  notice: string | null;
  onDismissError: () => void;
  onDismissNotice: () => void;
}

export function StatusBanners({
  error,
  notice,
  onDismissError,
  onDismissNotice
}: StatusBannersProps) {
  const { t } = useI18n();
  return (
    <>
      {error ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{error}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={onDismissError}>
            {t("common.dismiss")}
          </button>
        </div>
      ) : null}

      {notice ? (
        <div className="wg-banner wg-banner-ok" role="status">
          <span>{notice}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={onDismissNotice}>
            {t("common.ok")}
          </button>
        </div>
      ) : null}
    </>
  );
}
