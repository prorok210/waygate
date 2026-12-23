export type SettingsTabId = 'general' | 'clients' | 'infrastructure' | 'integrations' | 'access';

export type ClientsSettingsSectionId = 'sub-page' | 'templates';
export type InfrastructureSettingsSectionId = 'dns' | 'routing';
export type IntegrationsSettingsSectionId = 'telegram' | 'webhooks';
export type AccessSettingsSectionId = 'admins' | 'api-tokens' | 'system';

export type LegacySettingsTabId =
  'core' | 'sub-page' | 'dns' | 'routing' | 'telegram' | 'system' | 'admins' | 'api-tokens' | 'mirrors';

export function resolveLegacySettingsRedirect(
  rawTab: string | null,
  searchParams?: URLSearchParams,
): string | null {
  if (!rawTab) return null;
  const action = searchParams?.get('action');
  const withAction = (base: string) => (action ? `${base}&action=${encodeURIComponent(action)}` : base);
  switch (rawTab) {
    case 'mirrors':
      return withAction('/subscriptions?tab=mirrors&section=defaults');
    case 'core':
      return withAction('/settings?tab=clients&section=templates');
    case 'sub-page':
      return withAction('/settings?tab=clients&section=sub-page');
    case 'dns':
      return withAction('/settings?tab=infrastructure&section=dns');
    case 'routing':
      return withAction('/settings?tab=infrastructure&section=routing');
    case 'telegram':
      return withAction('/settings?tab=integrations');
    case 'admins':
      return withAction('/settings?tab=access&section=admins');
    case 'api-tokens':
      return withAction('/settings?tab=access&section=api-tokens');
    case 'system':
      return withAction('/settings?tab=access&section=system');
    default:
      return null;
  }
}

export function resolveSettingsTab(raw: string | null): SettingsTabId {
  switch (raw) {
    case 'clients':
    case 'infrastructure':
    case 'integrations':
    case 'access':
      return raw;
    case 'core':
    case 'sub-page':
      return 'clients';
    case 'dns':
    case 'routing':
      return 'infrastructure';
    case 'telegram':
      return 'integrations';
    case 'admins':
    case 'api-tokens':
    case 'system':
      return 'access';
    default:
      return 'general';
  }
}

export function resolveClientsSection(raw: string | null): ClientsSettingsSectionId {
  return raw === 'templates' ? 'templates' : 'sub-page';
}

export function resolveInfrastructureSection(raw: string | null): InfrastructureSettingsSectionId {
  return raw === 'routing' ? 'routing' : 'dns';
}

export function resolveIntegrationsSection(raw: string | null): IntegrationsSettingsSectionId {
  return raw === 'webhooks' ? 'webhooks' : 'telegram';
}

export function resolveAccessSection(raw: string | null, isOwner: boolean): AccessSettingsSectionId {
  if (raw === 'admins' || raw === 'api-tokens' || raw === 'system') return raw;
  return isOwner ? 'admins' : 'system';
}
