import { formatApiError } from '@/common/formatApiError';
import { InlineAlertBanner } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeConfigBannersProps {
  hasRemoteUpdate: boolean;
  onReloadLatest: () => void;
}

export function NodeConfigBanners({ hasRemoteUpdate, onReloadLatest }: NodeConfigBannersProps) {
  const { t, lang } = useI18n();

  if (!hasRemoteUpdate) return null;

  const remoteFormatted = formatApiError({
    code: 'REMOTE_UPDATE',
    message: t('nodes.workbench.remoteUpdateMessage'),
    lang,
  });

  return (
    <InlineAlertBanner
      severity="warning"
      title={remoteFormatted.title}
      message={remoteFormatted.message}
      action={{ label: t('nodes.workbench.reloadLatest'), onClick: onReloadLatest }}
    />
  );
}
