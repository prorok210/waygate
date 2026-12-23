import { useRef, useState } from 'react';
import type { Schemas } from '@/api/types';

export interface WorkbenchDraftOverrides {
  nodeId: number;
  mode?: Schemas['NodeConfigMode'];
  coreType?: string;
  coreConfig?: Record<string, unknown>;
  template?: string;
  rawBaseline?: string;
}

export function useWorkbenchDraftState(nodeId: number) {
  const [draftOverrides, setDraftOverrides] = useState<WorkbenchDraftOverrides | null>(null);
  const [previewResult, setPreviewResult] = useState<Schemas['NodeConfigPreviewDTO'] | null>(null);
  const [validationResult, setValidationResult] = useState<Schemas['NodeConfigValidationDTO'] | null>(null);
  const previewSeqRef = useRef(0);

  const clearPreview = () => {
    previewSeqRef.current += 1;
    setPreviewResult(null);
  };

  const resetDraftState = () => {
    clearPreview();
    setDraftOverrides(null);
  };

  const updateCoreConfig = (
    initialDriverConfig: Record<string, unknown>,
    updater: (prev: Record<string, unknown>) => Record<string, unknown>,
  ) => {
    clearPreview();
    setDraftOverrides((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId };
      return {
        ...base,
        coreConfig: updater(base.coreConfig ?? initialDriverConfig),
        template: undefined,
        rawBaseline: undefined,
      };
    });
  };

  const updateTemplate = (template: string, currentBaseline: string) => {
    clearPreview();
    setDraftOverrides((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId };
      return {
        ...base,
        nodeId,
        template,
        rawBaseline: base.rawBaseline ?? currentBaseline,
      };
    });
  };

  const updateMode = (mode: Schemas['NodeConfigMode'], clearTemplate: boolean) => {
    if (clearTemplate) clearPreview();
    setDraftOverrides((prev) => ({
      ...(prev?.nodeId === nodeId ? prev : { nodeId }),
      nodeId,
      mode,
      ...(clearTemplate && mode === 'managed' ? { template: undefined, rawBaseline: undefined } : {}),
    }));
  };

  return {
    activeOverrides: draftOverrides?.nodeId === nodeId ? draftOverrides : null,
    setDraftOverrides,
    previewResult,
    setPreviewResult,
    validationResult,
    setValidationResult,
    previewSeqRef,
    clearPreview,
    resetDraftState,
    updateCoreConfig,
    updateTemplate,
    updateMode,
  };
}
