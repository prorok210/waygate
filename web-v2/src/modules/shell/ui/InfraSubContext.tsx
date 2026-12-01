import type { ReactNode } from 'react';
import { SubHeaderStrip } from '@/common/ui';
import type { BreadcrumbSegment } from '@/common/ui';
import { useI18n } from '@/i18n';

export type InfraSection = 'nodes' | 'cores' | 'gateways' | 'providers';

export interface InfraSubContextProps {
  active: InfraSection;
  breadcrumbs: BreadcrumbSegment[];
  title: string;
  freshness?: string;
  actions?: ReactNode;
  className?: string;
}

export function InfraSubContext({
  active,
  breadcrumbs,
  title,
  freshness,
  actions,
  className,
}: InfraSubContextProps) {
  const { t } = useI18n();

  return (
    <SubHeaderStrip
      breadcrumbs={breadcrumbs}
      title={title}
      freshness={freshness}
      subContext={{
        label: t('nav.infraViews'),
        items: [
          { label: t('nav.nodes'), to: '/nodes', active: active === 'nodes' },
          { label: t('nav.coresShort'), to: '/cores', active: active === 'cores' },
          { label: t('nav.gateways'), to: '/gateways', active: active === 'gateways' },
          { label: t('nav.providers'), to: '/providers', active: active === 'providers' },
        ],
      }}
      actions={actions}
      className={className}
    />
  );
}
