import { describe, expect, it } from 'vitest';
import { translate, type TranslateFn } from '@/i18n';
import { findWorkbenchValidationIssue, replaceShortIdInConfig } from './workbenchValidation';

const t: TranslateFn = (key, vars) => translate('en', key, vars);

describe('workbenchValidation', () => {
  it('replaces short_ids cleanly on keypair generation instead of appending stale IDs', () => {
    const prev = {
      client_transport: 'xhttp',
      short_ids: ['a1b2c3d4e5f60708', 'c0ffee01', 'c0ffee02'],
    };
    const next = replaceShortIdInConfig(prev, 'deadbeef01');
    expect(next.short_ids).toEqual(['deadbeef01']);
    expect(prev.short_ids).toEqual(['a1b2c3d4e5f60708', 'c0ffee01', 'c0ffee02']);

    expect(replaceShortIdInConfig(prev, '   ')).toBe(prev);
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
});
