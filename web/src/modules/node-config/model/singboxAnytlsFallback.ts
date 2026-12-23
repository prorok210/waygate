import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';

export function readAnytlsFallback(ib: Schemas['SingboxInboundConfig']): {
  fallback_server: string;
  fallback_server_port: string;
} {
  const fb = ib.fallback;
  return {
    fallback_server: typeof fb?.server === 'string' ? fb.server : '',
    fallback_server_port: typeof fb?.server_port === 'number' ? String(fb.server_port) : '',
  };
}

export function applyAnytlsFallback(
  out: Schemas['SingboxInboundConfig'],
  serverRaw: string,
  portRaw: string,
): void {
  const server = serverRaw.trim();
  const port = /^\d+$/.test(portRaw.trim()) ? Number.parseInt(portRaw.trim(), 10) : undefined;
  if (server && port) {
    out.fallback = {
      server,
      server_port: port,
    };
  }
}

const RESERVED_LOOPBACK_FALLBACK_PORTS = new Set([8090, 8091, 9090, 9223, 10085]);

export function validateAnytlsFallback(
  serverRaw: string,
  portRaw: string,
  listenPort: number | undefined,
  t: TranslateFn,
): { fallback_server?: string; fallback_server_port?: string } {
  const server = serverRaw.trim();
  const portTrimmed = portRaw.trim();
  if (!server && !portTrimmed) return {};
  const errs: { fallback_server?: string; fallback_server_port?: string } = {};
  if (server !== '127.0.0.1' && server !== '::1') {
    errs.fallback_server = t('cores.singboxForm.validationAnytlsFallbackLoopback');
  }
  const fbPort = /^\d+$/.test(portTrimmed) ? Number.parseInt(portTrimmed, 10) : undefined;
  if (
    !fbPort ||
    fbPort < 1 ||
    fbPort > 65535 ||
    RESERVED_LOOPBACK_FALLBACK_PORTS.has(fbPort) ||
    (listenPort !== undefined && fbPort === listenPort)
  ) {
    errs.fallback_server_port = t('cores.singboxForm.validationAnytlsFallbackPort');
  }
  return errs;
}
