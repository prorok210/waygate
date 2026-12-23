import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { validateAllClientInbounds } from './clientInboundsValidation';
import { validateAllTransitInbounds } from './transitInboundsValidation';
import {
  buildSideBySideRows,
  computeLineDiff,
  countDiffChanges,
  formatByteBudget,
  formatConfigForDisplay,
  stableJson,
} from './configSyntax';
import { findHAProxyNumericValidationError, findXrayNumericValidationError } from './nodeNumericValidation';
import { validateSingboxConfig } from './singboxModel';
import { findXraySecurityValidationCode } from './xraySecurityModel';
import { findXrayTransitValidationCode } from './xrayTransitModel';

export function buildWorkbenchDiffState(input: {
  snapshot?: Schemas['NodeConfigSnapshotDTO'];
  previewResult: Schemas['NodeConfigPreviewDTO'] | null;
  draftMode: Schemas['NodeConfigMode'];
  draftTemplate: string;
  hasTemplateOverride: boolean;
  isDirty: boolean;
  configFormat: string;
}) {
  const { snapshot, previewResult, draftMode, draftTemplate, hasTemplateOverride, isDirty, configFormat } =
    input;
  const rawCandidate = previewResult
    ? previewResult.rendered_config
    : (draftMode === 'raw' || draftMode === 'template') && (isDirty || hasTemplateOverride)
      ? draftTemplate
      : (snapshot?.rendered_config ?? '');
  const shouldFormat = draftMode === 'managed' || Boolean(previewResult) || !isDirty;
  const candidateText = shouldFormat ? formatConfigForDisplay(rawCandidate, configFormat) : rawCandidate;
  const deployedText = formatConfigForDisplay(snapshot?.deployed_config ?? '', configFormat);
  const diffLines = computeLineDiff(candidateText, deployedText);
  return {
    candidateText,
    deployedText,
    candidateHash: previewResult?.rendered_hash ?? snapshot?.rendered_hash ?? '',
    deployedHash: snapshot?.deployed_hash ?? '',
    secretsMasked: previewResult ? previewResult.secrets_masked : (snapshot?.secrets_masked ?? true),
    diffLines,
    diffCounts: countDiffChanges(diffLines),
    sideBySideRows: buildSideBySideRows(diffLines),
  };
}

export interface WorkbenchValidationInput {
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  draftMode: Schemas['NodeConfigMode'];
  draftCoreType?: string;
  draftCoreConfig?: Record<string, unknown>;
  fallbackClientTransport?: string;
  isTemplateEmpty: boolean;
  editorJsonError: string | null;
  templateOverBudget: boolean;
  bodyOverBudget: boolean;
  templateBytes: number;
  maxTemplateBytes: number;
  totalBodyBytes: number;
  maxBodyBytes: number;
  objectFieldErrors: Record<string, string>;
  integerFieldErrors: Record<string, string>;
  hasRedactedTemplateLock: boolean;
  snapshotHasMaskedCustomTemplate: boolean;
}

export interface WorkbenchValidationIssue {
  severity: 'error' | 'warning';
  title: string;
  description: string;
  offerRevealSecrets?: boolean;
}

export function findWorkbenchValidationIssue(
  input: WorkbenchValidationInput,
  t: TranslateFn,
  lang: 'en' | 'ru' = 'en',
): WorkbenchValidationIssue | null {
  if (input.isTemplateEmpty) {
    return {
      severity: 'error',
      title: t('nodes.workbench.emptyBufferTitle'),
      description: t('nodes.workbench.emptyTemplateError', {
        kind: input.draftMode === 'raw' ? 'content' : 'template',
        mode: input.draftMode,
      }),
    };
  }
  if (input.editorJsonError) {
    return {
      severity: 'error',
      title: t('nodes.workbench.invalidJsonTitle'),
      description: input.editorJsonError,
    };
  }
  if (input.templateOverBudget || input.bodyOverBudget) {
    return {
      severity: 'error',
      title: t('nodes.workbench.budgetExceededTitle'),
      description: input.templateOverBudget
        ? t('nodes.workbench.templateOverBudget', {
            budget: formatByteBudget(input.templateBytes, input.maxTemplateBytes, lang),
          })
        : t('nodes.workbench.bodyOverBudget', {
            budget: formatByteBudget(input.totalBodyBytes, input.maxBodyBytes, lang),
          }),
    };
  }
  const objectErrKeys = Object.keys(input.objectFieldErrors);
  if (objectErrKeys.length > 0) {
    return {
      severity: 'error',
      title: t('nodes.workbench.invalidJsonTitle'),
      description: t('nodes.workbench.invalidCoreFieldJson', { fields: objectErrKeys.join(', ') }),
    };
  }
  const intErrKeys = Object.keys(input.integerFieldErrors);
  if (intErrKeys.length > 0) {
    return {
      severity: 'error',
      title: t('nodes.workbench.validationFailedTitle'),
      description: t('nodes.workbench.invalidCoreFieldInt', { fields: intErrKeys.join(', ') }),
    };
  }
  if (input.hasRedactedTemplateLock) {
    return {
      severity: 'warning',
      title: t('nodes.workbench.secretsRedactedTitle'),
      description: input.snapshotHasMaskedCustomTemplate
        ? t('nodes.workbench.secretsRedactedSnapshot')
        : t('nodes.workbench.secretsRedactedBuffer'),
      offerRevealSecrets: true,
    };
  }
  if (input.draftMode === 'managed' && input.draftCoreType === 'xray' && input.draftCoreConfig) {
    const xrayCode = findXraySecurityValidationCode(
      input.draftCoreConfig,
      input.fallbackClientTransport,
      input.node?.public_domain,
      input.node,
      input.dnsZones,
    );
    if (xrayCode) {
      const descMap = {
        tls_cert_required: t('cores.xrayForm.validationTlsCertRequired'),
        tls_key_required: t('cores.xrayForm.validationTlsKeyRequired'),
        tls_acme_domain_required: t('cores.xrayForm.validationTlsAcmeDomainRequired'),
        tls_acme_dns_provider_required: t('cores.xrayForm.validationTlsAcmeDnsProviderRequired'),
        tls_acme_domain_outside_zones: t('cores.xrayForm.validationTlsAcmeDomainOutsideZones'),
        tls_alpn_port_443_required: t('cores.xrayForm.validationTlsAlpnPort443Required'),
        none_vision_incompatible: t('cores.xrayForm.validationNoneVisionIncompatible'),
        split_requires_xhttp: t('cores.xrayForm.validationSplitRequiresXhttp'),
        split_address_required: t('cores.xrayForm.validationSplitAddressRequired'),
        split_node_required: t('cores.xrayForm.validationSplitNodeRequired'),
      };
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: descMap[xrayCode],
      };
    }
    const transitCode = findXrayTransitValidationCode(
      input.draftCoreConfig,
      input.node?.transit_transport || 'xhttp',
      input.node?.public_domain,
      input.node,
      input.dnsZones,
    );
    if (transitCode) {
      const transitDescMap = {
        transit_tls_cert_required: t('cores.xrayForm.validationTransitTlsCertRequired'),
        transit_tls_key_required: t('cores.xrayForm.validationTransitTlsKeyRequired'),
        transit_tls_acme_domain_required: t('cores.xrayForm.validationTransitTlsAcmeDomainRequired'),
        transit_tls_acme_dns_provider_required: t(
          'cores.xrayForm.validationTransitTlsAcmeDnsProviderRequired',
        ),
        transit_tls_acme_domain_outside_zones: t('cores.xrayForm.validationTransitTlsAcmeDomainOutsideZones'),
        transit_tls_alpn_port_443_required: t('cores.xrayForm.validationTransitTlsAlpnPort443Required'),
        transit_none_vision_incompatible: t('cores.xrayForm.validationTransitNoneVisionIncompatible'),
      };
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: transitDescMap[transitCode],
      };
    }
    const inboundErr = validateAllClientInbounds(input.draftCoreConfig, input.node, t, input.dnsZones);
    if (inboundErr) {
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: inboundErr,
      };
    }
    const transitInboundErr = validateAllTransitInbounds(
      input.draftCoreConfig,
      'xray',
      input.node,
      t,
      input.dnsZones,
    );
    if (transitInboundErr) {
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: transitInboundErr,
      };
    }
    const xrayNumericErr = findXrayNumericValidationError(input.draftCoreConfig, t);
    if (xrayNumericErr) {
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: xrayNumericErr,
      };
    }
  }
  if (input.draftMode === 'managed' && input.draftCoreType === 'haproxy' && input.draftCoreConfig) {
    const haproxyNumericErr = findHAProxyNumericValidationError(input.draftCoreConfig, t);
    if (haproxyNumericErr) {
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: haproxyNumericErr,
      };
    }
  }
  if (input.draftMode === 'managed' && input.draftCoreType === 'singbox' && input.draftCoreConfig) {
    const singboxErr = validateSingboxConfig(input.draftCoreConfig, t, {
      node: input.node,
      dnsZones: input.dnsZones,
    });
    if (singboxErr) {
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: singboxErr,
      };
    }
    const singboxTransitErr = validateAllTransitInbounds(
      input.draftCoreConfig,
      'singbox',
      input.node,
      t,
      input.dnsZones,
    );
    if (singboxTransitErr) {
      return {
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: singboxTransitErr,
      };
    }
  }
  return null;
}

export function computeWorkbenchBudgets(params: {
  draftMode: Schemas['NodeConfigMode'];
  draftCoreType: string;
  draftCoreConfig: Record<string, unknown>;
  draftTemplate: string;
  maxTemplateBytes: number;
  maxBodyBytes: number;
  getByteLength: (val: unknown) => number;
}) {
  const {
    draftMode,
    draftCoreType,
    draftCoreConfig,
    draftTemplate,
    maxTemplateBytes,
    maxBodyBytes,
    getByteLength,
  } = params;
  const templateBytes = draftMode === 'template' || draftMode === 'raw' ? getByteLength(draftTemplate) : 0;
  const templateOverBudget = templateBytes > maxTemplateBytes;
  const coreConfigBytes = getByteLength(draftCoreConfig);
  const totalBodyBytes = getByteLength({
    config_mode: draftMode,
    core_type: draftCoreType,
    core_config: draftCoreConfig,
    config_template: draftMode === 'managed' ? undefined : draftTemplate,
  });
  const bodyOverBudget = totalBodyBytes > maxBodyBytes || coreConfigBytes > maxBodyBytes;
  return {
    templateBytes,
    templateOverBudget,
    totalBodyBytes,
    bodyOverBudget,
    anyOverBudget: templateOverBudget || bodyOverBudget,
  };
}

export function resolveEditorJsonError(params: {
  draftMode: Schemas['NodeConfigMode'];
  managedJsonText: string | null;
  draftTemplate: string;
  isJsonEditor: boolean;
  parseJson: (text: string) => { ok: boolean; error?: string };
}): { managedJsonError: string | null; editorJsonError: string | null } {
  const { draftMode, managedJsonText, draftTemplate, isJsonEditor, parseJson } = params;
  const managedJsonParse =
    draftMode === 'managed' && managedJsonText !== null ? parseJson(managedJsonText) : { ok: true };
  const managedJsonError =
    draftMode === 'managed' && !managedJsonParse.ok ? (managedJsonParse.error ?? 'Invalid JSON') : null;
  const templateJsonParse =
    draftMode === 'managed' || !isJsonEditor || !draftTemplate.trim()
      ? { ok: true }
      : parseJson(draftTemplate);
  const editorJsonError =
    draftMode === 'managed'
      ? managedJsonError
      : isJsonEditor && !templateJsonParse.ok
        ? (templateJsonParse.error ?? 'Invalid JSON')
        : null;
  return { managedJsonError, editorJsonError };
}

export function computeWorkbenchDirty(params: {
  snapshot?: Schemas['NodeConfigSnapshotDTO'];
  isInitialSetup: boolean;
  draftMode: Schemas['NodeConfigMode'];
  draftCoreType: string;
  draftTemplate: string;
  hasTemplateOverride?: boolean;
  rawFallbackText?: string;
  managedJsonError: string | null;
  draftCoreConfig: Record<string, unknown>;
}): boolean {
  const {
    snapshot,
    isInitialSetup,
    draftMode,
    draftCoreType,
    draftTemplate,
    hasTemplateOverride = false,
    rawFallbackText = '',
    managedJsonError,
    draftCoreConfig,
  } = params;
  if (!snapshot) return false;
  if (isInitialSetup) return true;
  if (draftCoreType !== snapshot.core_type) return true;
  if (managedJsonError !== null) return true;
  // In saved Builder (managed) mode, template buffers are ignored by diff/payload.
  if (snapshot.config_mode === 'managed' && draftMode === 'managed') {
    return stableJson(draftCoreConfig) !== stableJson(snapshot.core_config);
  }
  // Purely switching from saved Builder (managed) mode to Raw/Template to inspect
  // rendered config must not trigger the dirty guard unless the operator edits the buffer.
  if (snapshot.config_mode === 'managed' && draftMode !== 'managed') {
    if (hasTemplateOverride) {
      const savedTemplate = snapshot.config_template ?? '';
      const baseline = savedTemplate.trim().length > 0 ? savedTemplate : rawFallbackText;
      if (draftTemplate !== baseline) return true;
    }
    return stableJson(draftCoreConfig) !== stableJson(snapshot.core_config);
  }
  if (draftMode !== snapshot.config_mode) return true;
  if (draftTemplate !== (snapshot.config_template ?? '')) return true;
  return stableJson(draftCoreConfig) !== stableJson(snapshot.core_config);
}

export function resolveWorkbenchTemplateState(params: {
  snapshot?: Schemas['NodeConfigSnapshotDTO'];
  previewResult: Schemas['NodeConfigPreviewDTO'] | null;
  draftMode: Schemas['NodeConfigMode'];
  overrideTemplate?: string;
  hasBuilderEdits: boolean;
  configFormat: string;
}): { rawFallbackText: string; draftTemplate: string; hasTemplateOverride: boolean } {
  const { snapshot, previewResult, draftMode, overrideTemplate, hasBuilderEdits, configFormat } = params;
  let rawFallbackText = '';
  if (draftMode === 'raw') {
    if (previewResult?.rendered_config) {
      rawFallbackText = formatConfigForDisplay(previewResult.rendered_config, configFormat);
    } else if (!((snapshot?.config_template ?? '').trim().length > 0 && !hasBuilderEdits)) {
      rawFallbackText = formatConfigForDisplay(snapshot?.rendered_config ?? '', configFormat);
    }
  }
  const hasTemplateOverride = overrideTemplate !== undefined;
  const draftTemplate = hasTemplateOverride
    ? overrideTemplate
    : previewResult?.rendered_config && draftMode === 'raw'
      ? formatConfigForDisplay(previewResult.rendered_config, configFormat)
      : (snapshot?.config_template ?? '') || rawFallbackText;
  return { rawFallbackText, draftTemplate, hasTemplateOverride };
}

export function supportsTopLevelShortIds(coreType: string): boolean {
  return coreType === 'xray';
}

export { supportsRealityIdentityCore } from '@/modules/nodes';

export function replaceShortIdInConfig(
  prev: Record<string, unknown>,
  shortId: string,
  coreType: string = 'xray',
): Record<string, unknown> {
  if (!supportsTopLevelShortIds(coreType)) return prev;
  const trimmed = shortId.trim();
  if (!trimmed) return prev;
  return { ...prev, short_ids: [trimmed] };
}

export function resolveWorkbenchDriverState(params: {
  snapshot?: Schemas['NodeConfigSnapshotDTO'];
  nodeCoreType?: string;
  initialDriver?: 'xray' | 'haproxy' | 'singbox';
  initialMode?: 'managed' | 'raw';
  overrideMode?: Schemas['NodeConfigMode'];
  overrideCoreType?: string;
}): {
  savedCoreType: string;
  isInitialSetup: boolean;
  draftMode: Schemas['NodeConfigMode'];
  draftCoreType: string;
  isCoreChanging: boolean;
} {
  const { snapshot, nodeCoreType, initialDriver, initialMode, overrideMode, overrideCoreType } = params;
  const savedCoreType = snapshot?.core_type ?? nodeCoreType ?? 'xray';
  const isInitialSetup = savedCoreType === 'none' || savedCoreType === '';
  const defaultCoreType = isInitialSetup ? (initialDriver ?? 'xray') : (initialDriver ?? savedCoreType);
  const draftMode: Schemas['NodeConfigMode'] =
    overrideMode ??
    (initialMode === 'raw' ? 'raw' : initialMode === 'managed' ? 'managed' : undefined) ??
    snapshot?.config_mode ??
    'managed';
  const draftCoreType = overrideCoreType ?? defaultCoreType;
  const isCoreChanging = Boolean(snapshot && !isInitialSetup && draftCoreType !== savedCoreType);
  return { savedCoreType, isInitialSetup, draftMode, draftCoreType, isCoreChanging };
}
