import { useMemo } from 'react';
import type { CoreFieldMetadataDTO, CoreSpecDTO, NodeDTO, RealityKeypairDTO } from '@/api/types';
import { InlineAlertBanner } from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveHAProxyFormValues, resolveXrayFormValues } from '../../model/nodeCoreModel';
import { GenericCoreFieldsSection } from './GenericCoreFieldsSection';
import { HAProxyFrontendsSection } from './HAProxyFrontendsSection';
import { HAProxyLimitsSection } from './HAProxyLimitsSection';
import { HAProxyRoutingSection } from './HAProxyRoutingSection';
import { XrayKeepaliveSection } from './XrayKeepaliveSection';
import { XrayRealitySection } from './XrayRealitySection';
import { XrayRoutingSniffingSection } from './XrayRoutingSniffingSection';
import { XraySplitDownloadSection } from './XraySplitDownloadSection';
import { XrayTransportSection } from './XrayTransportSection';

export interface NodeCoreFormProps {
  node?: NodeDTO;
  nodes?: readonly NodeDTO[];
  coreType: string;
  coreConfig: Record<string, unknown>;
  coreSpec?: CoreSpecDTO;
  hasJsonError: boolean;
  generatedKeypair: RealityKeypairDTO | null;
  keygenPending: boolean;
  applyKeysPending: boolean;
  onGenerateKeypair: () => void;
  onApplyKeys: () => void;
  onChangeConfig: (next: Record<string, unknown>) => void;
  activeRawObjects: Record<string, string>;
  activeRawArrays: Record<string, string>;
  activeRawIntegers: Record<string, string>;
  objectFieldErrors: Record<string, string>;
  integerFieldErrors: Record<string, string>;
  onDriverFieldChange: (field: CoreFieldMetadataDTO, rawVal: unknown) => void;
  onObjectFieldChange: (field: CoreFieldMetadataDTO, text: string) => void;
  onStringArrayFieldChange: (field: CoreFieldMetadataDTO, text: string) => void;
  onIntegerFieldChange: (field: CoreFieldMetadataDTO, text: string) => void;
}

export function NodeCoreForm({
  node,
  nodes,
  coreType,
  coreConfig,
  coreSpec,
  hasJsonError,
  generatedKeypair,
  keygenPending,
  applyKeysPending,
  onGenerateKeypair,
  onApplyKeys,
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

  const xrayValues = useMemo(() => resolveXrayFormValues(node, coreConfig), [node, coreConfig]);
  const haproxyValues = useMemo(() => resolveHAProxyFormValues(coreConfig), [coreConfig]);

  return (
    <div className="flex min-w-0 flex-col divide-y divide-line-divider">
      {hasJsonError ? (
        <div className="px-6 py-3">
          <InlineAlertBanner severity="warning" message={t('nodes.workbench.jsonFormFallbackWarn')} />
        </div>
      ) : null}

      {isXray ? (
        <>
          <XrayTransportSection values={xrayValues} coreConfig={coreConfig} onChangeConfig={onChangeConfig} />
          {xrayValues.client_transport === 'xhttp' || xrayValues.xhttp_download.enabled ? (
            <XraySplitDownloadSection
              values={xrayValues}
              nodes={nodes}
              coreConfig={coreConfig}
              onChangeConfig={onChangeConfig}
            />
          ) : null}
          <XrayRealitySection
            values={xrayValues}
            nodePublicDomain={node?.public_domain}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
            generatedKeypair={generatedKeypair}
            keygenPending={keygenPending}
            applyKeysPending={applyKeysPending}
            onGenerateKeypair={onGenerateKeypair}
            onApplyKeys={onApplyKeys}
          />
          <XrayKeepaliveSection values={xrayValues} coreConfig={coreConfig} onChangeConfig={onChangeConfig} />
          <XrayRoutingSniffingSection
            values={xrayValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
        </>
      ) : isHaproxy ? (
        <>
          <HAProxyFrontendsSection
            values={haproxyValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
          <HAProxyLimitsSection
            values={haproxyValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
          <HAProxyRoutingSection
            values={haproxyValues}
            coreConfig={coreConfig}
            onChangeConfig={onChangeConfig}
          />
        </>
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
