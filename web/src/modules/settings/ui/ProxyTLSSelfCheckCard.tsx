import type { Schemas } from '@/api/types';
import { Button, InlineAlertBanner, InsetMiniTile, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { SystemErrorState } from '../hooks/useSystemDatabase';

export interface ProxyTLSSelfCheckCardProps {
  data?: Schemas['ProxyTLSSelfCheckResponse'];
  loading: boolean;
  refreshing: boolean;
  error: SystemErrorState | null;
  onRefresh: () => void;
}

export function ProxyTLSSelfCheckCard({
  data,
  loading,
  refreshing,
  error,
  onRefresh,
}: ProxyTLSSelfCheckCardProps) {
  const { t } = useI18n();

  const translateWarning = (code: string): string => {
    switch (code) {
      case 'forwarded_headers_untrusted':
        return t('settings.system.proxyCheck.warnings.forwarded_headers_untrusted');
      case 'trust_proxy_without_forwarded_headers':
        return t('settings.system.proxyCheck.warnings.trust_proxy_without_forwarded_headers');
      case 'insecure_transport':
        return t('settings.system.proxyCheck.warnings.insecure_transport');
      case 'secure_cookies_never':
        return t('settings.system.proxyCheck.warnings.secure_cookies_never');
      case 'secure_cookies_always_over_http':
        return t('settings.system.proxyCheck.warnings.secure_cookies_always_over_http');
      default:
        return code;
    }
  };

  const isHealthy = data?.status === 'ok';
  const warnings = data?.warnings ?? [];

  return (
    <section
      aria-labelledby="system-proxy-check-heading"
      className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6"
    >
      <div className="flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex min-w-0 flex-col gap-1 sm:flex-1">
          <h2 id="system-proxy-check-heading" className="type-heading-display text-fg">
            {t('settings.system.proxyCheck.heading')}
          </h2>
          <p className="type-body text-fg-secondary">{t('settings.system.proxyCheck.description')}</p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {data ? (
            <StatusBadge
              variant={isHealthy ? 'up' : 'degraded'}
              label={
                isHealthy
                  ? t('settings.system.proxyCheck.okBadge')
                  : t('settings.system.proxyCheck.warningBadge')
              }
            />
          ) : null}
          <Button variant="secondary" size="sm" loading={refreshing} onClick={onRefresh}>
            {t('settings.system.databaseRefreshButton')}
          </Button>
        </div>
      </div>

      {loading ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Skeleton variant="row" />
          <Skeleton variant="row" />
          <Skeleton variant="row" />
          <Skeleton variant="row" />
        </div>
      ) : error && !data ? (
        <InlineAlertBanner
          severity="error"
          code={error.code}
          message={error.message}
          action={{ label: t('settings.retry'), onClick: onRefresh }}
        />
      ) : data ? (
        <div className="flex flex-col gap-4">
          {error ? (
            <InlineAlertBanner
              severity="error"
              code={error.code}
              message={error.message}
              action={{ label: t('settings.retry'), onClick: onRefresh }}
            />
          ) : null}

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <InsetMiniTile
              label={t('settings.system.proxyCheck.tileClientIp')}
              value={data.detected_client_ip}
              secondary={t('settings.system.proxyCheck.remoteSecondary', { addr: data.remote_addr })}
            />
            <InsetMiniTile
              label={t('settings.system.proxyCheck.tileProxyTrust')}
              value={
                data.via_trusted_proxy
                  ? t('settings.system.proxyCheck.viaTrustedProxy')
                  : data.trust_proxy_client
                    ? t('settings.system.proxyCheck.directTrustEnabled')
                    : t('settings.system.proxyCheck.directMode')
              }
              secondary={t('settings.system.proxyCheck.trustedCountSecondary', {
                count: data.trusted_proxies_count,
              })}
              tone={warnings.includes('forwarded_headers_untrusted') ? 'warn' : undefined}
            />
            <InsetMiniTile
              label={t('settings.system.proxyCheck.tileTransport')}
              value={
                data.effective_https
                  ? data.direct_tls
                    ? t('settings.system.proxyCheck.directTls')
                    : t('settings.system.proxyCheck.proxiedHttps')
                  : t('settings.system.proxyCheck.plainHttp')
              }
              secondary={
                data.forwarded_proto
                  ? `X-Forwarded-Proto: ${data.forwarded_proto}`
                  : t('settings.system.proxyCheck.noForwardedProto')
              }
              tone={data.effective_https ? 'ok' : 'warn'}
            />
            <InsetMiniTile
              label={t('settings.system.proxyCheck.tileCookies')}
              value={
                data.secure_cookie_resolved
                  ? t('settings.system.proxyCheck.cookieSecureOn')
                  : t('settings.system.proxyCheck.cookieSecureOff')
              }
              secondary={t('settings.system.proxyCheck.cookiePolicySecondary', {
                policy: data.secure_cookies_policy,
              })}
              tone={data.secure_cookie_resolved ? 'ok' : 'warn'}
            />
          </div>

          {warnings.length > 0 ? (
            <div className="flex flex-col gap-2">
              {warnings.map((code) => (
                <InlineAlertBanner
                  key={code}
                  severity="warning"
                  code={code}
                  message={translateWarning(code)}
                />
              ))}
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
