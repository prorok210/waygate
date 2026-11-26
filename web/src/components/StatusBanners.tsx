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
  return (
    <>
      {error ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{error}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={onDismissError}>
            Скрыть
          </button>
        </div>
      ) : null}

      {notice ? (
        <div className="wg-banner wg-banner-ok" role="status">
          <span>{notice}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={onDismissNotice}>
            OK
          </button>
        </div>
      ) : null}
    </>
  );
}
