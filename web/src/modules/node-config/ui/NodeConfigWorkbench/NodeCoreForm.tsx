import { Suspense, lazy } from 'react';
import type { Schemas } from '@/api/types';
import { InlineAlertBanner, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { GenericCoreFieldsSection } from './GenericCoreFieldsSection';

const LazyXrayCoreFormSections = lazy(() => import('./XrayCoreFormSections'));
const LazyHAProxyCoreFormSections = lazy(() => import('./HAProxyCoreFormSections'));
const LazySingboxCoreFormSections = lazy(() => import('./SingboxCoreFormSections'));

function CoreFormFallback() {
  return (
    <div data-testid="core-form-loading" aria-busy="true" className="flex flex-col gap-4 p-6">
      <Skeleton variant="text" className="h-5 w-48" />
      <Skeleton variant="card" className="h-28 w-full" />
      <Skeleton variant="card" className="h-28 w-full" />
    </div>
  );
}

export interface NodeCoreFormProps {
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  dnsZonesError?: string | null;
  nodes?: readonly Schemas['NodeDTO'][];
  chains?: readonly Schemas['ChainDTO'][];
  coreType: string;
  coreConfig: Record<string, unknown>;
  savedCoreConfig?: Record<string, unknown>;
  coreSpec?: Schemas['CoreSpecDTO'];
  hasJsonError: boolean;
  realityPublicKey?: string;
  keygenPending: boolean;
  onGenerateKeypair: () => void;
  onChangeConfig: (next: Record<string, unknown>) => void;
  activeRawObjects: Record<string, string>;
  activeRawArrays: Record<string, string>;
  activeRawIntegers: Record<string, string>;
  objectFieldErrors: Record<string, string>;
  integerFieldErrors: Record<string, string>;
  onDriverFieldChange: (field: Schemas['CoreFieldMetadataDTO'], rawVal: unknown) => void;
  onObjectFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
  onStringArrayFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
  onIntegerFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
}

export function NodeCoreForm({
  node,
  dnsProvider,
  dnsZones,
  dnsZonesError,
  nodes,
  chains,
  coreType,
  coreConfig,
  savedCoreConfig,
  coreSpec,
  hasJsonError,
  realityPublicKey,
  keygenPending,
  onGenerateKeypair,
  onChangeConfig,
  activeRawObjects,
  activeRawArrays,
  activeRawIntegers,
  objectFieldErrors,
  integerFieldErrors,
  onDriverFieldChange,
  onObjectFieldChange,
  onStringArrayFieldChange,
  onIntegerFieldChange,
}: NodeCoreFormProps) {
  const { t } = useI18n();
  const isXray = coreType === 'xray';
  const isHaproxy = coreType === 'haproxy';
  const isSingbox = coreType === 'singbox';

  return (
    <div className="flex min-w-0 flex-col divide-y divide-line-divider">
      {hasJsonError ? (
        <div className="px-6 py-3">
          <InlineAlertBanner severity="warning" message={t('nodes.workbench.jsonFormFallbackWarn')} />
        </div>
      ) : null}

      {isXray ? (
        <Suspense fallback={<CoreFormFallback />}>
          <LazyXrayCoreFormSections
            node={node}
            dnsProvider={dnsProvider}
            dnsZones={dnsZones}
            dnsZonesError={dnsZonesError}
            nodes={nodes}
            chains={chains}
            coreConfig={coreConfig}
            savedCoreConfig={savedCoreConfig}
            realityPublicKey={realityPublicKey}
            keygenPending={keygenPending}
            onGenerateKeypair={onGenerateKeypair}
            onChangeConfig={onChangeConfig}
          />
        </Suspense>
      ) : isHaproxy ? (
        <Suspense fallback={<CoreFormFallback />}>
          <LazyHAProxyCoreFormSections coreConfig={coreConfig} onChangeConfig={onChangeConfig} />
        </Suspense>
      ) : isSingbox ? (
        <Suspense fallback={<CoreFormFallback />}>
          <LazySingboxCoreFormSections
            node={node}
            dnsProvider={dnsProvider}
            dnsZones={dnsZones}
            dnsZonesError={dnsZonesError}
            nodes={nodes}
            chains={chains}
            coreConfig={coreConfig}
            savedCoreConfig={savedCoreConfig}
            realityPublicKey={realityPublicKey}
            keygenPending={keygenPending}
            onGenerateKeypair={onGenerateKeypair}
            onChangeConfig={onChangeConfig}
          />
        </Suspense>
      ) : (
        <div className="p-6">
          <GenericCoreFieldsSection
            coreSpec={coreSpec}
            coreConfig={coreConfig}
            activeRawObjects={activeRawObjects}
            activeRawArrays={activeRawArrays}
            activeRawIntegers={activeRawIntegers}
            objectFieldErrors={objectFieldErrors}
            integerFieldErrors={integerFieldErrors}
            onDriverFieldChange={onDriverFieldChange}
            onObjectFieldChange={onObjectFieldChange}
            onStringArrayFieldChange={onStringArrayFieldChange}
            onIntegerFieldChange={onIntegerFieldChange}
          />
        </div>
      )}
    </div>
  );
}
