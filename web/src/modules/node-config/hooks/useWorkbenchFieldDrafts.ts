import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';

export interface UseWorkbenchFieldDraftsOptions {
  nodeId: number;
  activeCoreSpec?: Schemas['CoreSpecDTO'];
  onClearPreview: () => void;
  onUpdateCoreConfig: (updater: (prev: Record<string, unknown>) => Record<string, unknown>) => void;
}

export function useWorkbenchFieldDrafts({
  nodeId,
  activeCoreSpec,
  onClearPreview,
  onUpdateCoreConfig,
}: UseWorkbenchFieldDraftsOptions) {
  const [fieldRawDrafts, setFieldRawDrafts] = useState<{
    nodeId: number;
    objects: Record<string, string>;
    arrays: Record<string, string>;
    integers: Record<string, string>;
  } | null>(null);

  const activeRawObjects = useMemo(
    () => (fieldRawDrafts?.nodeId === nodeId ? fieldRawDrafts.objects : {}),
    [fieldRawDrafts, nodeId],
  );
  const activeRawArrays = useMemo(
    () => (fieldRawDrafts?.nodeId === nodeId ? fieldRawDrafts.arrays : {}),
    [fieldRawDrafts, nodeId],
  );
  const activeRawIntegers = useMemo(
    () => (fieldRawDrafts?.nodeId === nodeId ? fieldRawDrafts.integers : {}),
    [fieldRawDrafts, nodeId],
  );

  const objectFieldErrors = useMemo(() => {
    const errs: Record<string, string> = {};
    for (const field of activeCoreSpec?.fields ?? []) {
      if (field.type !== 'object') continue;
      const raw = activeRawObjects[field.name];
      if (raw === undefined || raw.trim() === '') continue;
      try {
        const parsed: unknown = JSON.parse(raw);
        if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
          errs[field.name] = 'Must be a valid JSON object (e.g. {"enabled": true}).';
        }
      } catch {
        errs[field.name] = 'Invalid JSON object syntax.';
      }
    }
    return errs;
  }, [activeCoreSpec, activeRawObjects]);

  const integerFieldErrors = useMemo(() => {
    const errs: Record<string, string> = {};
    for (const field of activeCoreSpec?.fields ?? []) {
      if (field.type !== 'integer') continue;
      const raw = activeRawIntegers[field.name];
      if (raw === undefined) continue;
      const trimmed = raw.trim();
      if (trimmed === '') {
        errs[field.name] = `${field.label} must be a whole integer.`;
        continue;
      }
      if (!/^-?\d+$/.test(trimmed)) {
        errs[field.name] = `${field.label} must be a valid integer (no decimals or scientific notation).`;
        continue;
      }
      const parsed = Number(trimmed);
      if (!Number.isFinite(parsed) || !Number.isSafeInteger(parsed)) {
        errs[field.name] = `${field.label} is outside the safe integer range.`;
      }
    }
    return errs;
  }, [activeCoreSpec, activeRawIntegers]);

  const handleDriverFieldChange = (field: Schemas['CoreFieldMetadataDTO'], rawVal: unknown) => {
    onUpdateCoreConfig((prev) => ({ ...prev, [field.name]: rawVal }));
  };

  const handleObjectFieldChange = (field: Schemas['CoreFieldMetadataDTO'], text: string) => {
    onClearPreview();
    setFieldRawDrafts((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId, objects: {}, arrays: {}, integers: {} };
      return { ...base, objects: { ...base.objects, [field.name]: text } };
    });
    if (text.trim() === '') {
      onUpdateCoreConfig((prev) => {
        const next = { ...prev };
        delete next[field.name];
        return next;
      });
      return;
    }
    try {
      const parsed: unknown = JSON.parse(text);
      if (typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)) {
        onUpdateCoreConfig((prev) => ({ ...prev, [field.name]: parsed }));
      }
    } catch {
      // Surfaced via objectFieldErrors
    }
  };

  const handleStringArrayFieldChange = (field: Schemas['CoreFieldMetadataDTO'], text: string) => {
    onClearPreview();
    setFieldRawDrafts((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId, objects: {}, arrays: {}, integers: {} };
      return { ...base, arrays: { ...base.arrays, [field.name]: text } };
    });
    const parsedItems = text
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    onUpdateCoreConfig((prev) => ({ ...prev, [field.name]: parsedItems }));
  };

  const handleIntegerFieldChange = (field: Schemas['CoreFieldMetadataDTO'], text: string) => {
    onClearPreview();
    setFieldRawDrafts((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId, objects: {}, arrays: {}, integers: {} };
      return { ...base, integers: { ...base.integers, [field.name]: text } };
    });
    const trimmed = text.trim();
    if (!/^-?\d+$/.test(trimmed)) return;
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed) || !Number.isSafeInteger(parsed)) return;
    handleDriverFieldChange(field, parsed);
  };

  return {
    activeRawObjects,
    activeRawArrays,
    activeRawIntegers,
    objectFieldErrors,
    integerFieldErrors,
    hasObjectFieldErrors: Object.keys(objectFieldErrors).length > 0,
    hasIntegerFieldErrors: Object.keys(integerFieldErrors).length > 0,
    clearFieldRawDrafts: () => setFieldRawDrafts(null),
    handleDriverFieldChange,
    handleObjectFieldChange,
    handleStringArrayFieldChange,
    handleIntegerFieldChange,
  };
}
