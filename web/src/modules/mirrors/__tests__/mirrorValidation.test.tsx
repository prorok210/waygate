import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { MOCK_MIRRORS } from '@/app/mocks/mirrorStore';
import { renderWithProviders } from '@/test/testUtils';
import {
  isValidMirrorDomain,
  parseMirrorPort,
  summarizeMirrorsByNode,
  validateMirrorForm,
  type MirrorFormValues,
} from '../model/mirrorValidation';
import { MirrorStatusBadge } from '../ui/MirrorStatusBadge';
import { NodeMirrorIndicator } from '../ui/NodeMirrorIndicator';

const MESSAGES = {
  nodeRequired: 'node required',
  domainRequired: 'domain required',
  domainInvalid: 'domain invalid',
  portRange: 'port range',
  certRequired: 'cert required',
  keyRequired: 'key required',
  certPairRequired: 'cert pair required',
};

function makeValues(overrides: Partial<MirrorFormValues> = {}): MirrorFormValues {
  return {
    node_id: '4',
    domain: 'sub.example.com',
    listen_mode: 'dedicated_port',
    listen_port: '2096',
    tls_mode: 'custom_pem',
    cert_pem: 'CERT_PEM',
    key_pem: 'KEY_PEM',
    replaceCert: true,
    enabled: true,
    ...overrides,
  };
}

describe('mirrorValidation', () => {
  it('validates FQDN hostnames and rejects URLs, spaces, and IPv4 literals', () => {
    expect(isValidMirrorDomain('sub.example.com')).toBe(true);
    expect(isValidMirrorDomain('a-1.cdn.example.org.')).toBe(true);
    expect(isValidMirrorDomain('')).toBe(false);
    expect(isValidMirrorDomain('localhost')).toBe(false);
    expect(isValidMirrorDomain('203.0.113.10')).toBe(false);
    expect(isValidMirrorDomain('https://sub.example.com')).toBe(false);
    expect(isValidMirrorDomain('sub.example.com:2096')).toBe(false);
    expect(isValidMirrorDomain('bad domain.example.com')).toBe(false);
  });

  it('parses mirror ports strictly within 1..65535', () => {
    expect(parseMirrorPort('2096')).toBe(2096);
    expect(parseMirrorPort('443')).toBe(443);
    expect(parseMirrorPort('65535')).toBe(65535);
    expect(parseMirrorPort('0')).toBeNull();
    expect(parseMirrorPort('65536')).toBeNull();
    expect(parseMirrorPort('-1')).toBeNull();
    expect(parseMirrorPort('84a')).toBeNull();
  });

  it('validates create and edit form modes cleanly', () => {
    expect(validateMirrorForm(makeValues(), false, MESSAGES)).toEqual({});

    expect(
      validateMirrorForm(
        makeValues({
          node_id: '',
          domain: '198.51.100.1',
          listen_port: '70000',
          cert_pem: '',
          key_pem: '',
        }),
        false,
        MESSAGES,
      ),
    ).toEqual({
      node_id: MESSAGES.nodeRequired,
      domain: MESSAGES.domainInvalid,
      listen_port: MESSAGES.portRange,
      cert_pem: MESSAGES.certRequired,
      key_pem: MESSAGES.keyRequired,
    });

    // Editing without replacing certificate allows empty cert/key fields
    expect(
      validateMirrorForm(
        makeValues({
          cert_pem: '',
          key_pem: '',
          replaceCert: false,
        }),
        true,
        MESSAGES,
      ),
    ).toEqual({});

    // Providing only one side of cert/key when replaceCert is false requires pair
    expect(
      validateMirrorForm(
        makeValues({
          cert_pem: 'ONLY_CERT',
          key_pem: '',
          replaceCert: false,
        }),
        true,
        MESSAGES,
      ),
    ).toEqual({
      cert_pem: MESSAGES.certPairRequired,
      key_pem: MESSAGES.certPairRequired,
    });
  });

  it('summarizes mirrors by node ID accurately', () => {
    const summary = summarizeMirrorsByNode(MOCK_MIRRORS);
    expect(summary[4]).toEqual({
      total: 2,
      active: 1,
      degraded: 1,
      error: 0,
      urls: ['https://sub-fi.example.com:2096', 'https://backup-fi.example.com:8443'],
    });
    expect(summary[99]).toBeUndefined();
  });
});

describe('Mirror status badges and table indicator', () => {
  it('renders localized status labels for each mirror status', () => {
    renderWithProviders(
      <div>
        <MirrorStatusBadge status="active" />
        <MirrorStatusBadge status="provisioning" />
        <MirrorStatusBadge status="degraded" />
        <MirrorStatusBadge status="error" />
        <MirrorStatusBadge status="disabled" />
      </div>,
    );
    expect(screen.getByText('Active')).toBeInTheDocument();
    expect(screen.getByText('Provisioning')).toBeInTheDocument();
    expect(screen.getByText('Degraded')).toBeInTheDocument();
    expect(screen.getByText('Error')).toBeInTheDocument();
    expect(screen.getByText('Disabled')).toBeInTheDocument();
  });

  it('renders NodeMirrorIndicator only when summary has mirrors', () => {
    const summary = summarizeMirrorsByNode(MOCK_MIRRORS);
    const { rerender } = renderWithProviders(<NodeMirrorIndicator summary={undefined} />);
    expect(screen.queryByTestId('node-mirror-indicator')).not.toBeInTheDocument();

    rerender(<NodeMirrorIndicator summary={summary[4]} />);
    const pill = screen.getByTestId('node-mirror-indicator');
    expect(pill).toHaveTextContent('1/2');
  });
});
