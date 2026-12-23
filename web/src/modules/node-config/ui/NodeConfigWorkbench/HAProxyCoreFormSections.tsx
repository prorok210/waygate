import { useMemo } from 'react';
import { resolveHAProxyFormValues } from '../../model/nodeCoreModel';
import { HAProxyFrontendsSection } from './HAProxyFrontendsSection';
import { HAProxyLimitsSection } from './HAProxyLimitsSection';
import { HAProxyRoutingSection } from './HAProxyRoutingSection';

export interface HAProxyCoreFormSectionsProps {
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
}

export function HAProxyCoreFormSections({ coreConfig, onChangeConfig }: HAProxyCoreFormSectionsProps) {
  const haproxyValues = useMemo(() => resolveHAProxyFormValues(coreConfig), [coreConfig]);

  return (
    <>
      <HAProxyFrontendsSection
        values={haproxyValues}
        coreConfig={coreConfig}
        onChangeConfig={onChangeConfig}
      />
      <HAProxyLimitsSection values={haproxyValues} coreConfig={coreConfig} onChangeConfig={onChangeConfig} />
      <HAProxyRoutingSection values={haproxyValues} coreConfig={coreConfig} onChangeConfig={onChangeConfig} />
    </>
  );
}

export default HAProxyCoreFormSections;
