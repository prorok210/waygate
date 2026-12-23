import { useNavigate } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { Button, Check, NavNodes, Pill, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface EmptyClusterOnboardingProps {
  hasNodes: boolean;
  hasConfiguredCore: boolean;
  hasChains: boolean;
  hasSubscriptions: boolean;
  firstUnconfiguredNodeId?: number | null;
  canMutate: boolean;
  onAddNode: () => void;
  onDismiss?: () => void;
  className?: string;
}

export function EmptyClusterOnboarding({
  hasNodes,
  hasConfiguredCore,
  hasChains,
  hasSubscriptions,
  firstUnconfiguredNodeId = null,
  canMutate,
  onAddNode,
  onDismiss,
  className,
}: EmptyClusterOnboardingProps) {
  const navigate = useNavigate();
  const { t } = useI18n();

  const steps = [
    {
      id: 'node',
      done: hasNodes,
      title: t('overview.onboarding.stepNodeTitle'),
      description: t('overview.onboarding.stepNodeDesc'),
      actionLabel: t('overview.onboarding.stepNodeCta'),
      onAction: onAddNode,
      primary: !hasNodes,
    },
    {
      id: 'core',
      done: hasConfiguredCore,
      title: t('overview.onboarding.stepCoreTitle'),
      description: t('overview.onboarding.stepCoreDesc'),
      actionLabel: t('overview.onboarding.stepCoreCta'),
      onAction: () =>
        firstUnconfiguredNodeId !== null
          ? void navigate({
              to: '/nodes/$id',
              params: { id: String(firstUnconfiguredNodeId) },
              search: { tab: 'core' },
            })
          : void navigate({ to: '/nodes' }),
      primary: hasNodes && !hasConfiguredCore,
    },
    {
      id: 'chain',
      done: hasChains,
      title: t('overview.onboarding.stepChainTitle'),
      description: t('overview.onboarding.stepChainDesc'),
      actionLabel: t('overview.onboarding.stepChainCta'),
      onAction: () => void navigate({ to: '/chains/new' }),
      primary: hasNodes && hasConfiguredCore && !hasChains,
    },
    {
      id: 'user',
      done: hasSubscriptions,
      title: t('overview.onboarding.stepUserTitle'),
      description: t('overview.onboarding.stepUserDesc'),
      actionLabel: t('overview.onboarding.stepUserCta'),
      onAction: () => void navigate({ to: '/users', search: { action: 'new' } }),
      primary: hasNodes && hasConfiguredCore && hasChains && !hasSubscriptions,
    },
  ];

  const completedCount = steps.filter((step) => step.done).length;

  return (
    <section
      data-testid="empty-cluster-onboarding"
      aria-labelledby="onboarding-checklist-heading"
      className={cn(
        'waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5',
        className,
      )}
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-3">
          <div className="grid size-10 shrink-0 place-items-center rounded-md border border-line-hairline bg-accent-tint text-accent-signal">
            <NavNodes size={20} />
          </div>
          <div className="flex flex-col gap-1">
            <h2 id="onboarding-checklist-heading" className="type-heading text-fg">
              {t('overview.onboarding.title')}
            </h2>
            <p className="type-meta text-fg-secondary">{t('overview.onboarding.subtitle')}</p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Pill size="sm" className="mono border-line-hairline bg-elevated text-fg-secondary">
            {t('overview.onboarding.progress', { done: completedCount, total: steps.length })}
          </Pill>
          <Button
            variant="secondary"
            size="sm"
            onClick={() =>
              void navigate({ to: '/settings', search: { tab: 'infrastructure', section: 'dns' } })
            }
          >
            {t('overview.configureProviders')}
          </Button>
          {onDismiss ? (
            <Button variant="ghost" size="sm" data-testid="onboarding-dismiss-btn" onClick={onDismiss}>
              {t('overview.onboarding.dismiss')}
            </Button>
          ) : null}
        </div>
      </div>

      <ol className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-4">
        {steps.map((step) => (
          <li
            key={step.id}
            data-testid={`onboarding-step-${step.id}`}
            data-done={step.done ? 'true' : 'false'}
            className={cn(
              'flex h-full flex-col justify-between gap-3 rounded-md border p-3.5',
              step.done ? 'border-ok/35 bg-ok-tint/20' : 'border-line-hairline bg-elevated/45',
            )}
          >
            <div className="flex flex-col gap-1.5">
              <div className="flex items-center justify-between gap-2">
                <span className="type-table font-semibold text-fg">{step.title}</span>
                {step.done ? (
                  <span className="grid size-5 shrink-0 place-items-center rounded-full bg-ok-tint text-ok">
                    <Check size={12} />
                  </span>
                ) : null}
              </div>
              <p className="type-meta text-fg-secondary">{step.description}</p>
            </div>

            {canMutate ? (
              <div className="pt-1">
                <Button
                  variant={step.primary ? 'primary' : 'secondary'}
                  size="sm"
                  className="w-full"
                  leftIcon={step.primary ? <Plus size={14} /> : undefined}
                  onClick={step.onAction}
                >
                  {step.actionLabel}
                </Button>
              </div>
            ) : null}
          </li>
        ))}
      </ol>
    </section>
  );
}
