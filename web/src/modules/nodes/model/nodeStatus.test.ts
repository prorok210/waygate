import { describe, expect, it } from 'vitest';
import { resolveActiveCoreVersion } from './nodeStatus';

describe('resolveActiveCoreVersion', () => {
  it('returns null when core_type is none or core_configured is false', () => {
    expect(
      resolveActiveCoreVersion({
        core_type: 'none',
        core_configured: false,
        last_core_version: '25.5.1',
        last_xray_version: '25.5.1',
        installed_cores: [
          { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        ],
      }),
    ).toBeNull();

    expect(
      resolveActiveCoreVersion({
        core_type: 'xray',
        core_configured: false,
        last_core_version: '25.5.1',
        last_xray_version: '25.5.1',
      }),
    ).toBeNull();
  });

  it('ignores installed_cores entries where available is false even if a stale version is present', () => {
    expect(
      resolveActiveCoreVersion({
        core_type: 'xray',
        core_configured: true,
        last_core_version: '',
        last_xray_version: '',
        installed_cores: [
          { type: 'xray', available: false, version: '25.4.0', service_active: false, managed: false },
        ],
      }),
    ).toBeNull();

    expect(
      resolveActiveCoreVersion({
        core_type: 'xray',
        core_configured: true,
        last_core_version: '25.5.1',
        last_xray_version: '',
        installed_cores: [
          { type: 'xray', available: false, version: '25.4.0', service_active: false, managed: false },
        ],
      }),
    ).toBe('v25.5.1');
  });

  it('normalizes leading v/V prefix without duplicating v', () => {
    expect(
      resolveActiveCoreVersion({
        core_type: 'xray',
        core_configured: true,
        last_core_version: '',
        last_xray_version: '',
        installed_cores: [
          { type: 'xray', available: true, version: 'v25.5.1', service_active: true, managed: true },
        ],
      }),
    ).toBe('v25.5.1');

    expect(
      resolveActiveCoreVersion({
        core_type: 'xray',
        core_configured: true,
        last_core_version: 'V25.6.0',
        last_xray_version: '',
      }),
    ).toBe('v25.6.0');
  });

  it('uses last_core_version for HAProxy and never falls back to Xray version fields', () => {
    expect(
      resolveActiveCoreVersion(
        {
          core_type: 'haproxy',
          core_configured: true,
          last_core_version: '2.8.5',
          last_xray_version: '25.5.1',
        },
        '25.5.1',
      ),
    ).toBe('v2.8.5');

    expect(
      resolveActiveCoreVersion(
        {
          core_type: 'haproxy',
          core_configured: true,
          last_core_version: '',
          last_xray_version: '25.5.1',
        },
        '25.5.1',
      ),
    ).toBeNull();
  });

  it('falls back to lastXrayVersion override and last_xray_version for Xray nodes', () => {
    expect(
      resolveActiveCoreVersion(
        {
          core_type: 'xray',
          core_configured: true,
          last_core_version: '',
          last_xray_version: '25.1.0',
        },
        '25.2.0',
      ),
    ).toBe('v25.2.0');

    expect(
      resolveActiveCoreVersion({
        core_type: 'xray',
        core_configured: true,
        last_core_version: '',
        last_xray_version: '25.1.0',
      }),
    ).toBe('v25.1.0');
  });
});
