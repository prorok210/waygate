import type { ReactNode } from 'react';
import { SubHeaderStrip } from '../../components/ui';
import type { BreadcrumbSegment } from '../../components/ui';

export type InfraSection = 'nodes' | 'gateways' | 'providers';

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
          { label: 'Gateways', to: '/gateways', active: active === 'gateways' },
          { label: 'Providers', to: '/providers', active: active === 'providers' },
        ],
      }}
      actions={actions}
      className={className}
    />
  );
}
