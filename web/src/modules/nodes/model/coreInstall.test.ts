import { describe, expect, it } from 'vitest';
import {
  buildInstallNodeCoreRequest,
  classifyCoreInstallError,
  isCoreInstallActive,
  isCoreInstallTerminal,
  resolveInstalledXrayInfo,
  sanitizeInstallErrorMessage,
  validateCoreInstallSha256,
  validateCoreInstallSourceUrl,
  validateCoreInstallVersion,
  versionsMatch,
} from './coreInstall';

const VALID_SHA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';

describe('coreInstall model', () => {
  it('validates semver versions matching backend regex fail-closed', () => {
    expect(validateCoreInstallVersion('v25.3.6')).toBeNull();
    expect(validateCoreInstallVersion('25.5.1')).toBeNull();
    expect(validateCoreInstallVersion('v25.5.1-rc1.2')).toBeNull();
    expect(validateCoreInstallVersion('')).toBe('required');
    expect(validateCoreInstallVersion('   ')).toBe('required');
    expect(validateCoreInstallVersion('v25.3')).toBe('invalid_format');
    expect(validateCoreInstallVersion('v25.3.6/../../etc/passwd')).toBe('invalid_format');
    expect(validateCoreInstallVersion('v25.3.6;rm -rf /')).toBe('invalid_format');
    expect(validateCoreInstallVersion(`v1.0.${'0'.repeat(65)}`)).toBe('too_long');
  });

  it('validates mandatory 64-char hex sha256 strictly', () => {
    expect(validateCoreInstallSha256(VALID_SHA)).toBeNull();
    expect(validateCoreInstallSha256(VALID_SHA.toUpperCase())).toBeNull();
    expect(validateCoreInstallSha256('')).toBe('required');
    expect(validateCoreInstallSha256('abc123')).toBe('invalid_format');
    expect(validateCoreInstallSha256(`${VALID_SHA.slice(0, 63)}g`)).toBe('invalid_format');
    expect(validateCoreInstallSha256(`${VALID_SHA}0`)).toBe('invalid_format');
  });

  it('validates optional source_url against XTLS/Xray-core GitHub releases allowlist', () => {
    expect(validateCoreInstallSourceUrl('')).toBeNull();
    expect(
      validateCoreInstallSourceUrl(
        'https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
      ),
    ).toBeNull();

    // Non-HTTPS, wrong host, custom port, credentials, fragment, traversal, encoded traversal
    expect(
      validateCoreInstallSourceUrl(
        'http://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
      ),
    ).toBe('invalid_url');
    expect(
      validateCoreInstallSourceUrl(
        'https://evil.example.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
      ),
    ).toBe('invalid_url');
    expect(
      validateCoreInstallSourceUrl(
        'https://github.com:8443/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
      ),
    ).toBe('invalid_url');
    expect(
      validateCoreInstallSourceUrl(
        'https://user:pass@github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
      ),
    ).toBe('invalid_url');
    expect(
      validateCoreInstallSourceUrl(
        'https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip#frag',
      ),
    ).toBe('invalid_url');
    expect(
      validateCoreInstallSourceUrl(
        'https://github.com/XTLS/Xray-core/releases/download/v25.5.1/../../other/repo/file.zip',
      ),
    ).toBe('invalid_url');
    expect(
      validateCoreInstallSourceUrl(
        'https://github.com/XTLS/Xray-core/releases/download/v25.5.1/%2e%2e/file.zip',
      ),
    ).toBe('invalid_url');
    expect(validateCoreInstallSourceUrl('https://github.com/XTLS/Xray-core/releases/download/')).toBe(
      'invalid_url',
    );
    expect(
      validateCoreInstallSourceUrl(
        'https://github.com/SagerNet/sing-box/releases/download/v1.12.0/sing-box-1.12.0-linux-amd64.tar.gz',
        'singbox',
      ),
    ).toBeNull();
    expect(
      validateCoreInstallSourceUrl(
        'https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
        'singbox',
      ),
    ).toBe('invalid_url');
  });

  it('builds singbox install requests cleanly', () => {
    expect(
      buildInstallNodeCoreRequest({
        coreType: 'singbox',
        version: '1.12.0',
        sha256: VALID_SHA,
        delivery: 'direct',
        sourceUrl: '',
        reinstall: false,
      }),
    ).toEqual({
      core_type: 'singbox',
      version: '1.12.0',
      sha256: VALID_SHA,
      delivery: 'direct',
      reinstall: false,
    });
  });

  it('compares versions ignoring leading v and builds normalized InstallNodeCoreRequest', () => {
    expect(versionsMatch('v25.5.1', '25.5.1')).toBe(true);
    expect(versionsMatch('25.5.1', 'V25.5.1')).toBe(true);
    expect(versionsMatch('v25.5.1', 'v25.5.2')).toBe(false);
    expect(versionsMatch('', 'v25.5.1')).toBe(false);

    expect(
      buildInstallNodeCoreRequest({
        version: ' v25.5.1 ',
        sha256: ` ${VALID_SHA.toUpperCase()} `,
        delivery: 'proxy_via_cp',
        sourceUrl: '  ',
        reinstall: true,
      }),
    ).toEqual({
      core_type: 'xray',
      version: 'v25.5.1',
      sha256: VALID_SHA,
      delivery: 'proxy_via_cp',
      reinstall: true,
    });
  });

  it('classifies active vs terminal states and API errors accurately', () => {
    expect(isCoreInstallActive('downloading')).toBe(true);
    expect(isCoreInstallActive('verifying')).toBe(true);
    expect(isCoreInstallActive('testing')).toBe(true);
    expect(isCoreInstallActive('switching')).toBe(true);
    expect(isCoreInstallActive('restarting')).toBe(true);
    expect(isCoreInstallActive('idle')).toBe(false);
    expect(isCoreInstallActive('succeeded')).toBe(false);

    expect(isCoreInstallTerminal('succeeded')).toBe(true);
    expect(isCoreInstallTerminal('rolled_back')).toBe(true);
    expect(isCoreInstallTerminal('failed')).toBe(true);
    expect(isCoreInstallTerminal('idle')).toBe(false);

    expect(classifyCoreInstallError({ status: 409, code: 'install_in_progress', error: 'busy' })).toEqual({
      kind: 'install_in_progress',
    });
    expect(
      classifyCoreInstallError({ status: 409, code: 'version_already_installed', error: 'exists' }),
    ).toEqual({ kind: 'version_already_installed' });
    expect(classifyCoreInstallError({ status: 400, code: 'sha256_mismatch', error: 'bad hash' })).toEqual({
      kind: 'sha256_mismatch',
    });
    expect(sanitizeInstallErrorMessage('bad\x00error\nline')).toBe('bad error line');
  });

  it('resolves installed Xray info from installed_cores and fallback fields', () => {
    expect(
      resolveInstalledXrayInfo({
        core_type: 'none',
        installed_cores: [
          { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        ],
        last_core_version: '',
        last_xray_version: '',
        last_seen_at: '2026-12-01T00:00:00Z',
      }),
    ).toMatchObject({ state: 'installed', version: '25.5.1', managed: true });

    expect(
      resolveInstalledXrayInfo({
        core_type: 'none',
        installed_cores: [{ type: 'xray', available: false, service_active: false, managed: false }],
        last_core_version: '',
        last_xray_version: '',
        last_seen_at: '2026-12-01T00:00:00Z',
      }),
    ).toMatchObject({ state: 'not_installed', managed: false });

    // Empty installed_cores (e.g. before first health poll after Save & Apply) must not
    // falsely claim the active core is uninstalled even when last_seen_at is populated.
    expect(
      resolveInstalledXrayInfo({
        core_type: 'xray',
        installed_cores: [],
        last_core_version: '',
        last_xray_version: '',
        last_seen_at: '2026-12-01T00:00:00Z',
      }),
    ).toMatchObject({ state: 'unknown', managed: false });

    expect(
      resolveInstalledXrayInfo({
        core_type: 'xray',
        installed_cores: [],
        last_core_version: '25.5.1',
        last_xray_version: '25.5.1',
        last_seen_at: '2026-12-01T00:00:00Z',
      }),
    ).toMatchObject({ state: 'installed', version: '25.5.1', managed: false });
  });
});
