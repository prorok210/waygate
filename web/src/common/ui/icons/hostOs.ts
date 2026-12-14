export type HostOsKey =
  | 'debian'
  | 'ubuntu'
  | 'alpine'
  | 'rocky'
  | 'alma'
  | 'centos'
  | 'fedora'
  | 'arch'
  | 'opensuse'
  | 'nixos'
  | 'freebsd'
  | 'redhat'
  | 'darwin'
  | 'linux'
  | 'unknown';

export function resolveHostOsKey(distroId?: string, distro?: string, os?: string): HostOsKey {
  const candidates = [distroId, distro, os]
    .filter((v): v is string => typeof v === 'string' && v.trim().length > 0)
    .map((v) => v.trim().toLowerCase());

  for (const raw of candidates) {
    if (raw.includes('debian') || raw.includes('raspbian')) return 'debian';
    if (raw.includes('ubuntu')) return 'ubuntu';
    if (raw.includes('alpine')) return 'alpine';
    if (raw.includes('rocky')) return 'rocky';
    if (raw.includes('alma')) return 'alma';
    if (raw.includes('centos')) return 'centos';
    if (raw.includes('fedora')) return 'fedora';
    if (raw.includes('arch') || raw.includes('manjaro') || raw.includes('endeavour')) return 'arch';
    if (raw.includes('suse') || raw.includes('sles')) return 'opensuse';
    if (raw.includes('nixos') || raw === 'nix') return 'nixos';
    if (raw.includes('freebsd')) return 'freebsd';
    if (raw.includes('rhel') || raw.includes('red hat') || raw.includes('redhat')) return 'redhat';
    if (raw.includes('darwin') || raw.includes('macos') || raw.includes('mac os')) return 'darwin';
  }

  if (candidates.some((raw) => raw.includes('linux'))) {
    return 'linux';
  }

  return 'unknown';
}
