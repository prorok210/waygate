import { useMemo } from 'react';
import type { ChainDTO, CoreFieldMetadataDTO, CoreSpecDTO, NodeDTO, RealityKeypairDTO } from '@/api/types';
import { InlineAlertBanner, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveHAProxyFormValues, resolveXrayFormValues } from '../../model/nodeCoreModel';
import { GenericCoreFieldsSection } from './GenericCoreFieldsSection';
import { HAProxyFrontendsSection } from './HAProxyFrontendsSection';
import { HAProxyLimitsSection } from './HAProxyLimitsSection';
import { HAProxyRoutingSection } from './HAProxyRoutingSection';
import { RenderedConfigPreview } from './RenderedConfigPreview';
import { XrayKeepaliveSection } from './XrayKeepaliveSection';
import { XrayRealitySection } from './XrayRealitySection';
import { XrayRoutingSniffingSection } from './XrayRoutingSniffingSection';
import { XrayTransportSection } from './XrayTransportSection';

export interface NodeCoreFormProps {
  nodeId: number;
  node?: NodeDTO;
  coreType: string;
  coreConfig: Record<string, unknown>;
  coreSpec?: CoreSpecDTO;
  chains?: readonly ChainDTO[];
  nodes?: readonly NodeDTO[];
  candidateText: string;
  configFormat: string;
  renderedFilename: string;
  secretsMasked: boolean;
  hasJsonError: boolean;
  generatedKeypair: RealityKeypairDTO | null;
  keygenPending: boolean;
  applyKeysPending: boolean;
  onGenerateKeypair: () => void;
  onApplyKeys: () => void;
  onChangeConfig: (next: Record<string, unknown>) => void;
  onCopyPreview: () => void;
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
  nodeId,
  node,
  coreType,
  coreConfig,
  coreSpec,
  chains = [],
  nodes,
  candidateText,
  configFormat,
  renderedFilename,
  secretsMasked,
  hasJsonError,
  generatedKeypair,
  keygenPending,
  applyKeysPending,
  onGenerateKeypair,
  onApplyKeys,
  onChangeConfig,
  onCopyPreview,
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

  const xrayValues = useMemo(() => resolveXrayFormValues(node, coreConfig), [node, coreConfig]);
  const haproxyValues = useMemo(() => resolveHAProxyFormValues(coreConfig), [coreConfig]);

  const isXray = coreType === 'xray';
  const isHaproxy = coreType === 'haproxy';

  return (
    <div className="grid grid-cols-1 gap-4 p-4 xl:grid-cols-12">
      <div className="flex min-w-0 flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-4 xl:col-span-7">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="type-heading text-fg">
            {isXray
              ? t('nodes.workbench.specializedXrayTitle')
              : isHaproxy
                ? t('nodes.workbench.specializedHaproxyTitle')
                : coreSpec?.display_name || coreType}
          </h3>
          <StatusBadge
            tone={isHaproxy ? 'orchid' : 'violet'}
            label={isHaproxy ? t('nodes.workbench.sniRelayBadge') : t('nodes.workbench.structuredFormBadge')}
            size="sm"
          />
        </div>

        {hasJsonError ? (
          <InlineAlertBanner severity="warning" message={t('nodes.workbench.jsonFormFallbackWarn')} />
        ) : null}

        {isXray ? (
          <div className="flex flex-col gap-4">
            <XrayTransportSection
              values={xrayValues}
              coreConfig={coreConfig}
              onChangeConfig={onChangeConfig}
            />
            <XrayRealitySection
              values={xrayValues}
              coreConfig={coreConfig}
              onChangeConfig={onChangeConfig}
              generatedKeypair={generatedKeypair}
              keygenPending={keygenPending}
              applyKeysPending={applyKeysPending}
              onGenerateKeypair={onGenerateKeypair}
              onApplyKeys={onApplyKeys}
            />
            <XrayKeepaliveSection
              values={xrayValues}
              coreConfig={coreConfig}
              onChangeConfig={onChangeConfig}
            />
            <XrayRoutingSniffingSection
              values={xrayValues}
              coreConfig={coreConfig}
              onChangeConfig={onChangeConfig}
            />
          </div>
        ) : isHaproxy ? (
          <div className="flex flex-col gap-4">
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
              nodeId={nodeId}
              values={haproxyValues}
              coreConfig={coreConfig}
              chains={chains}
              nodes={nodes}
              renderedConfig={candidateText}
              onChangeConfig={onChangeConfig}
            />
          </div>
        ) : (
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
        )}
      </div>

      <div className="min-w-0 xl:col-span-5">
        <RenderedConfigPreview
          text={candidateText}
          configFormat={configFormat}
          filename={renderedFilename}
          secretsMasked={secretsMasked}
          hasSyntaxError={hasJsonError}
          onCopy={onCopyPreview}
        />
      </div>
    </div>
  );
}
