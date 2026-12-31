import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, CopyableValue, LiveDot, Probe } from '@/common/ui';
import { useI18n } from '@/i18n';

function InlineIpReachability({
  check,
  drifted,
  onClick,
}: {
  check?: Schemas['IPCheckDTO'] | null;
  drifted?: boolean;
  onClick?: () => void;
}) {
  const { t } = useI18n();
  if (!check && !drifted) return null;

  const content = (
    <>
      {drifted ? (
        <span className="inline-flex h-5 shrink-0 items-center rounded-sm bg-warn-tint px-1.5 text-[0.6875rem] leading-none font-medium text-warn">
          {t('nodes.ipTab.ipFamilyDrifted')}
        </span>
      ) : null}
      {check ? (
        check.ok ? (
          <span
            translate="no"
            className="type-mono-sm shrink-0 whitespace-nowrap text-ok tabular-nums"
            title={check.detail || undefined}
          >
            {check.rtt_ms} {t('common.unitMs')} ✓
          </span>
        ) : (
          <span
            className="type-meta shrink-0 font-medium whitespace-nowrap text-crit"
            title={check.detail || undefined}
          >
            {t('ip.checks.statusFailed')}
          </span>
        )
      ) : null}
    </>
  );

  if (onClick) {
    return (
      <button
        type="button"
        onClick={onClick}
        className="inline-flex min-h-9 shrink-0 cursor-pointer items-center gap-1 rounded-sm px-1 -mx-1 transition-opacity hover:opacity-85 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:mx-0 md:min-h-0 md:px-0"
      >
        {content}
      </button>
    );
  }
  return <span className="inline-flex shrink-0 items-center gap-1">{content}</span>;
}

function InlineIpProbeButton({
  pending,
  onClick,
  testId,
}: {
  pending: boolean;
  onClick: () => void;
  testId?: string;
}) {
  const { t } = useI18n();
  return (
    <button
      type="button"
      data-testid={testId}
      disabled={pending}
      onClick={onClick}
      title={t('nodes.ipTab.runIpCheck')}
      aria-label={t('nodes.ipTab.runIpCheck')}
      className={cn(
        'inline-flex size-9 shrink-0 cursor-pointer items-center justify-center rounded-sm text-fg-muted/75 transition-colors hover:bg-elevated/70 hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:cursor-not-allowed disabled:opacity-50 md:size-6',
        pending && 'animate-pulse text-accent-signal',
      )}
    >
      <Probe size={13} aria-hidden="true" />
    </button>
  );
}

export interface NodeEndpointsCardProps {
  node: Schemas['NodeDTO'];
  latestIpv4Check?: Schemas['IPCheckDTO'] | null;
  latestIpv6Check?: Schemas['IPCheckDTO'] | null;
  runCheckPending?: boolean;
  onRunIpCheck?: () => void;
  onOpenChecksDrawer?: () => void;
  canMutate?: boolean;
}

export function NodeEndpointsCard({
  node,
  latestIpv4Check = null,
  latestIpv6Check = null,
  runCheckPending = false,
  onRunIpCheck,
  onOpenChecksDrawer,
  canMutate = true,
}: NodeEndpointsCardProps) {
  const { t } = useI18n();
  const hasCheckFailure =
    (latestIpv4Check !== null && !latestIpv4Check.ok) || (latestIpv6Check !== null && !latestIpv6Check.ok);

  return (
    <section
      data-testid="node-header-endpoints"
      aria-label={t('nodes.header.endpointsColumn')}
      className="waygate-card flex min-w-0 flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex min-h-7 flex-wrap items-center justify-between gap-2">
        <h3 className="type-heading text-fg">{t('nodes.header.endpointsColumn')}</h3>

        {onOpenChecksDrawer ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            data-testid="node-ip-checks-history-btn"
            onClick={onOpenChecksDrawer}
          >
            <span className="inline-flex items-center gap-1.5">
              {hasCheckFailure ? <LiveDot tone="crit" live={false} size="sm" /> : null}
              <span>{t('nodes.header.checkHistory')}</span>
            </span>
          </Button>
        ) : null}
      </div>

      <dl className="m-0 divide-y divide-line-divider/70">
        <div className="flex min-h-10 items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.ipv4Label')}</dt>
          <dd className="m-0 flex min-w-0 flex-wrap items-center justify-end gap-1.5">
            <CopyableValue
              value={node.public_ipv4 || ''}
              label={t('nodes.header.ipv4Label')}
              align="end"
              className="font-medium text-fg"
            />
            <InlineIpReachability
              check={latestIpv4Check}
              drifted={Boolean(node.ipv4_drift && node.detected_ipv4)}
              onClick={onOpenChecksDrawer}
            />
            {canMutate && onRunIpCheck && node.public_ipv4 ? (
              <InlineIpProbeButton
                pending={runCheckPending}
                onClick={onRunIpCheck}
                testId="node-run-ip-check-btn"
              />
            ) : null}
          </dd>
        </div>

        <div className="flex min-h-10 items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
          <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.ipv6Label')}</dt>
          <dd className="m-0 flex min-w-0 flex-wrap items-center justify-end gap-1.5">
            <CopyableValue
              value={node.public_ipv6 || ''}
              label={t('nodes.header.ipv6Label')}
              valueTestId="header-endpoint-ipv6"
              align="end"
              className="text-fg-secondary"
            />
            <InlineIpReachability
              check={latestIpv6Check}
              drifted={Boolean(node.ipv6_drift && node.detected_ipv6)}
              onClick={onOpenChecksDrawer}
            />
            {canMutate && onRunIpCheck && node.public_ipv6 ? (
              <InlineIpProbeButton
                pending={runCheckPending}
                onClick={onRunIpCheck}
                testId={!node.public_ipv4 ? 'node-run-ip-check-btn' : undefined}
              />
            ) : null}
          </dd>
        </div>

        {node.public_domain ? (
          <div className="flex min-h-10 items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
            <dt className="type-meta shrink-0 text-fg-muted">{t('nodes.header.domainLabel')}</dt>
            <dd className="m-0 flex min-w-0 flex-1 justify-end">
              <CopyableValue
                value={node.public_domain}
                label={t('nodes.header.domainLabel')}
                align="end"
                className="text-fg-secondary"
              />
            </dd>
          </div>
        ) : null}

        {node.wg_ip ? (
          <div className="flex min-h-10 items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
            <dt className="type-meta shrink-0 text-fg-muted" title={t('nodes.addDrawer.wgIp')}>
              {t('nodes.header.wg0Label')}
            </dt>
            <dd className="m-0 flex min-w-0 flex-1 justify-end">
              <CopyableValue
                value={node.wg_ip}
                label={t('nodes.header.wg0Label')}
                align="end"
                className="text-fg-secondary"
              />
            </dd>
          </div>
        ) : null}
      </dl>
    </section>
  );
}
