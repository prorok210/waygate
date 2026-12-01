import type { ReactNode } from 'react';
import { SubHeaderStrip } from '@/common/ui';
import type { BreadcrumbSegment } from '@/common/ui';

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
  return (
    <SubHeaderStrip
      breadcrumbs={breadcrumbs}
      title={title}
      freshness={freshness}
      subContext={{
        label: 'Infrastructure views',
        items: [
          { label: 'Nodes', to: '/nodes', active: active === 'nodes' },
          { label: 'Cores', to: '/cores', active: active === 'cores' },
          { label: 'Gateways', to: '/gateways', active: active === 'gateways' },
          { label: 'Providers', to: '/providers', active: active === 'providers' },
        ],
      }}
      actions={actions}
      className={className}
    />
  );
}
