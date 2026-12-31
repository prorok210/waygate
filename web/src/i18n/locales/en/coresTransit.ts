export const coresTransitEn = {
  validationTransitTlsCertRequired:
    'Transit TLS Certificate Path is required when transit security mode is TLS.',
  validationTransitTlsKeyRequired:
    'Transit TLS Private Key Path is required when transit security mode is TLS.',
  validationTransitTlsAcmeDomainRequired:
    'Set a valid domain name in Transit TLS SNI or Node Public Domain for Managed ACME transit TLS.',
  validationTransitTlsAcmeDnsProviderRequired:
    'Bind a DNS provider in node Endpoints (or Edit settings) to use DNS-01 Managed ACME for transit.',
  validationTransitTlsAcmeDomainOutsideZones:
    'Transit TLS domain does not belong to any DNS zone owned by this node’s DNS provider.',
  validationTransitTlsAlpnPort443Required:
    'Transit TLS-ALPN-01 requires external port 443 (clear Transit CDN Port or set 443).',
  validationTransitNoneVisionIncompatible:
    'Transit transport "vision" cannot be combined with loopback transit security mode "none".',
  transitSecurityModeLabel: 'Transit Security Mode',
  transitSecurityReality: 'REALITY',
  transitSecurityTls: 'TLS 1.3',
  transitSecurityNone: 'Plaintext (Loopback)',
  transitTransportXhttpHint: 'XHTTP stream parameters used for incoming inter-node transit hops.',
  transitTransportWsHint: 'WebSocket parameters matched by upstream hop outbounds.',
  transitTransportGrpcHint: 'gRPC service name matched by upstream hop outbounds.',
  transitTransportHttpUpgradeHint: 'HTTPUpgrade path and Host header for reverse-proxy/CDN transit.',
  transitTransportVisionHint: 'VLESS Vision (xtls-rprx-vision) operates over REALITY or TLS 1.3.',
  transitXhttpPath: 'Transit XHTTP Path',
  transitXhttpMode: 'Transit XHTTP Mode',
  transitXhttpHost: 'Transit XHTTP Host',
  transitWsPath: 'Transit WebSocket Path',
  transitWsHost: 'Transit WebSocket Host',
  transitGrpcServiceName: 'Transit gRPC Service Name',
  transitHttpUpgradePath: 'Transit HTTPUpgrade Path',
  transitHttpUpgradeHost: 'Transit HTTPUpgrade Host',
  transitTlsSni: 'Transit TLS SNI',
  transitTlsAlpn: 'Transit TLS ALPN',
  transitTlsCertFile: 'Transit TLS Certificate File',
  transitTlsKeyFile: 'Transit TLS Private Key File',
  transitNoneListenAddr: 'Transit Loopback Bind Address',
  transitNoneNotice:
    'Transit listener binds strictly to loopback so a local reverse proxy or tunnel handles TLS termination.',
  transitCdnHost: 'Transit CDN / Edge Host',
  transitCdnHostPlaceholder: 'cdn-transit.example.com',
  transitCdnHostHint: 'Optional hostname or public IP dialed by upstream hops instead of direct node IP.',
  transitCdnPort: 'Transit CDN / Edge Port',
  transitCdnPortHint:
    'External port dialed by upstream hops (defaults to 443 in None mode or Transit Port otherwise).',
} as const;
