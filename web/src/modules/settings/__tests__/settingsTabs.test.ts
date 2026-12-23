import { describe, expect, it } from 'vitest';
import {
  resolveAccessSection,
  resolveClientsSection,
  resolveInfrastructureSection,
  resolveLegacySettingsRedirect,
  resolveSettingsTab,
} from '../model/settingsTabs';

describe('settingsTabs (5-tab IA & legacy redirects)', () => {
  it('redirects all legacy ?tab= values to canonical 5-tab URLs and preserves action=new', () => {
    expect(resolveLegacySettingsRedirect('mirrors')).toBe('/subscriptions?tab=mirrors&section=defaults');
    expect(resolveLegacySettingsRedirect('core')).toBe('/settings?tab=clients&section=templates');
    expect(resolveLegacySettingsRedirect('sub-page')).toBe('/settings?tab=clients&section=sub-page');
    expect(resolveLegacySettingsRedirect('dns', new URLSearchParams('tab=dns&action=new'))).toBe(
      '/settings?tab=infrastructure&section=dns&action=new',
    );
    expect(resolveLegacySettingsRedirect('mirrors', new URLSearchParams('tab=mirrors&action=new'))).toBe(
      '/subscriptions?tab=mirrors&section=defaults&action=new',
    );
    expect(resolveLegacySettingsRedirect('admins', new URLSearchParams('tab=admins&action=invite'))).toBe(
      '/settings?tab=access&section=admins&action=invite',
    );
    expect(resolveLegacySettingsRedirect('routing')).toBe('/settings?tab=infrastructure&section=routing');
    expect(resolveLegacySettingsRedirect('telegram')).toBe('/settings?tab=integrations');
    expect(resolveLegacySettingsRedirect('admins')).toBe('/settings?tab=access&section=admins');
    expect(resolveLegacySettingsRedirect('api-tokens')).toBe('/settings?tab=access&section=api-tokens');
    expect(resolveLegacySettingsRedirect('system')).toBe('/settings?tab=access&section=system');
    expect(resolveLegacySettingsRedirect('general')).toBeNull();
    expect(resolveLegacySettingsRedirect('clients')).toBeNull();
  });

  it('resolves canonical tabs and default sections cleanly', () => {
    expect(resolveSettingsTab('general')).toBe('general');
    expect(resolveSettingsTab('clients')).toBe('clients');
    expect(resolveSettingsTab('infrastructure')).toBe('infrastructure');
    expect(resolveSettingsTab('integrations')).toBe('integrations');
    expect(resolveSettingsTab('access')).toBe('access');
    expect(resolveSettingsTab('unknown')).toBe('general');
    expect(resolveClientsSection('templates')).toBe('templates');
    expect(resolveClientsSection(null)).toBe('sub-page');
    expect(resolveInfrastructureSection('routing')).toBe('routing');
    expect(resolveInfrastructureSection(null)).toBe('dns');
    expect(resolveAccessSection(null, true)).toBe('admins');
    expect(resolveAccessSection(null, false)).toBe('system');
  });
});
