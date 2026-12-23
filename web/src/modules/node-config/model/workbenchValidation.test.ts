import { describe, expect, it } from 'vitest';
import { translate, type TranslateFn } from '@/i18n';
import {
  computeWorkbenchDirty,
  findWorkbenchValidationIssue,
  replaceShortIdInConfig,
  supportsRealityIdentityCore,
  supportsTopLevelShortIds,
} from './workbenchValidation';

const t: TranslateFn = (key, vars) => translate('en', key, vars);

describe('workbenchValidation', () => {
  it('classifies REALITY identity and top-level short_ids core capabilities accurately', () => {
    expect(supportsTopLevelShortIds('xray')).toBe(true);
    expect(supportsTopLevelShortIds('singbox')).toBe(false);
    expect(supportsTopLevelShortIds('haproxy')).toBe(false);

    expect(supportsRealityIdentityCore('xray')).toBe(true);
    expect(supportsRealityIdentityCore('singbox')).toBe(true);
    expect(supportsRealityIdentityCore('haproxy')).toBe(false);
    expect(supportsRealityIdentityCore('none')).toBe(false);
  });
  it('replaces short_ids cleanly on keypair generation for xray and leaves non-xray configs unchanged', () => {
    const prev = {
      client_transport: 'xhttp',
      short_ids: ['a1b2c3d4e5f60708', 'c0ffee01', 'c0ffee02'],
    };
    const next = replaceShortIdInConfig(prev, 'deadbeef01', 'xray');
    expect(next.short_ids).toEqual(['deadbeef01']);
    expect(prev.short_ids).toEqual(['a1b2c3d4e5f60708', 'c0ffee01', 'c0ffee02']);

    expect(replaceShortIdInConfig(prev, '   ', 'xray')).toBe(prev);

    const singboxPrev = { transit_transport: 'grpc', transit_port: 8444 };
    expect(replaceShortIdInConfig(singboxPrev, 'deadbeef01', 'singbox')).toBe(singboxPrev);
    expect(singboxPrev).not.toHaveProperty('short_ids');

    const haproxyPrev = { bind_ipv4: true };
    expect(replaceShortIdInConfig(haproxyPrev, 'deadbeef01', 'haproxy')).toBe(haproxyPrev);
  });

  it('skips primary TLS validation when primary_inbound_enabled is false', () => {
    const issue = findWorkbenchValidationIssue(
      {
        draftMode: 'managed',
        draftCoreType: 'xray',
        draftCoreConfig: {
          primary_inbound_enabled: false,
          security_mode: 'tls',
          transit_transport: 'xhttp',
        },
        fallbackClientTransport: 'xhttp',
        isTemplateEmpty: false,
        editorJsonError: null,
        templateOverBudget: false,
        bodyOverBudget: false,
        templateBytes: 0,
        maxTemplateBytes: 10000,
        totalBodyBytes: 100,
        maxBodyBytes: 10000,
        objectFieldErrors: {},
        integerFieldErrors: {},
        hasRedactedTemplateLock: false,
        snapshotHasMaskedCustomTemplate: false,
      },
      t,
    );
    expect(issue).toBeNull();
  });

  it('keeps workbench clean when inspecting Raw tab from managed mode without editing', () => {
    const snapshot = {
      node_id: 1,
      core_type: 'xray',
      config_mode: 'managed' as const,
      config_template: '',
      core_config: { client_transport: 'xhttp' },
      rendered_config: '{\n  "inbounds": []\n}',
      rendered_hash: 'abc',
      deployed_config: '{\n  "inbounds": []\n}',
      deployed_hash: 'abc',
      in_sync: true,
      secrets_masked: false,
    };

    // Pure tab switch to Raw without editing buffer is clean.
    expect(
      computeWorkbenchDirty({
        snapshot,
        isInitialSetup: false,
        draftMode: 'raw',
        draftCoreType: 'xray',
        draftTemplate: '{\n  "inbounds": []\n}',
        hasTemplateOverride: false,
        rawFallbackText: '{\n  "inbounds": []\n}',
        managedJsonError: null,
        draftCoreConfig: { client_transport: 'xhttp' },
      }),
    ).toBe(false);

    // Editing the Raw buffer marks the draft dirty.
    expect(
      computeWorkbenchDirty({
        snapshot,
        isInitialSetup: false,
        draftMode: 'raw',
        draftCoreType: 'xray',
        draftTemplate: '{\n  "inbounds": [{}]\n}',
        hasTemplateOverride: true,
        rawFallbackText: '{\n  "inbounds": []\n}',
        managedJsonError: null,
        draftCoreConfig: { client_transport: 'xhttp' },
      }),
    ).toBe(true);

    // Returning to managed mode ignores stale template overrides when core_config is clean.
    expect(
      computeWorkbenchDirty({
        snapshot,
        isInitialSetup: false,
        draftMode: 'managed',
        draftCoreType: 'xray',
        draftTemplate: '{\n  "inbounds": [{}]\n}',
        hasTemplateOverride: true,
        rawFallbackText: '{\n  "inbounds": []\n}',
        managedJsonError: null,
        draftCoreConfig: { client_transport: 'xhttp' },
      }),
    ).toBe(false);

    // Switching from saved template mode to raw marks dirty because config_mode changes.
    expect(
      computeWorkbenchDirty({
        snapshot: { ...snapshot, config_mode: 'template', config_template: '{}' },
        isInitialSetup: false,
        draftMode: 'raw',
        draftCoreType: 'xray',
        draftTemplate: '{}',
        hasTemplateOverride: false,
        rawFallbackText: '{}',
        managedJsonError: null,
        draftCoreConfig: { client_transport: 'xhttp' },
      }),
    ).toBe(true);

    // Whitespace-only config_template still falls back to rawFallbackText baseline.
    expect(
      computeWorkbenchDirty({
        snapshot: { ...snapshot, config_template: '   ' },
        isInitialSetup: false,
        draftMode: 'raw',
        draftCoreType: 'xray',
        draftTemplate: '{\n  "inbounds": []\n}',
        hasTemplateOverride: true,
        rawFallbackText: '{\n  "inbounds": []\n}',
        managedJsonError: null,
        draftCoreConfig: { client_transport: 'xhttp' },
      }),
    ).toBe(false);
  });
});
