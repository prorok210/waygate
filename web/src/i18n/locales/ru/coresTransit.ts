export const coresTransitRu = {
  validationTransitTlsCertRequired: 'Для транзитного режима TLS 1.3 укажите путь к TLS-сертификату.',
  validationTransitTlsKeyRequired: 'Для транзитного режима TLS 1.3 укажите путь к приватному ключу TLS.',
  validationTransitTlsAcmeDomainRequired:
    'Укажите корректный домен в Transit TLS SNI или в публичном домене узла для ACME TLS.',
  validationTransitTlsAcmeDnsProviderRequired:
    'Привяжите DNS-провайдер в блоке «Адреса» (или в редактировании узла) для DNS-01 ACME транзита.',
  validationTransitTlsAcmeDomainOutsideZones:
    'Домен транзитного TLS не принадлежит ни одной DNS-зоне провайдера узла.',
  validationTransitTlsAlpnPort443Required:
    'Для транзитного TLS-ALPN-01 внешний порт должен быть 443 (очистите порт CDN или укажите 443).',
  validationTransitNoneVisionIncompatible:
    'Транзитный транспорт «vision» нельзя использовать вместе с loopback-режимом «none».',
  transitSecurityModeLabel: 'Безопасность транзита',
  transitSecurityReality: 'REALITY',
  transitSecurityTls: 'TLS 1.3',
  transitSecurityNone: 'Без TLS (Loopback)',
  transitTransportXhttpHint: 'Параметры XHTTP-потока для входящих транзитных соединений.',
  transitTransportWsHint: 'Параметры WebSocket, согласованные с исходящими шагами цепочки.',
  transitTransportGrpcHint: 'Имя gRPC-сервиса, согласованное с исходящими шагами цепочки.',
  transitTransportHttpUpgradeHint: 'Путь и заголовок Host для HTTPUpgrade через обратный прокси или CDN.',
  transitTransportVisionHint: 'VLESS Vision (xtls-rprx-vision) поддерживается с REALITY или TLS 1.3.',
  transitXhttpPath: 'XHTTP Path транзита',
  transitXhttpMode: 'XHTTP Mode транзита',
  transitXhttpHost: 'XHTTP Host транзита',
  transitWsPath: 'WebSocket Path транзита',
  transitWsHost: 'WebSocket Host транзита',
  transitGrpcServiceName: 'Имя сервиса gRPC транзита',
  transitHttpUpgradePath: 'HTTPUpgrade Path транзита',
  transitHttpUpgradeHost: 'HTTPUpgrade Host транзита',
  transitTlsSni: 'TLS SNI транзита',
  transitTlsAlpn: 'TLS ALPN транзита',
  transitTlsCertFile: 'Файл сертификата TLS транзита',
  transitTlsKeyFile: 'Файл приватного ключа TLS транзита',
  transitNoneListenAddr: 'Loopback-адрес прослушивания транзита',
  transitNoneNotice:
    'Транзитный сервер привязывается строго к loopback, чтобы TLS завершался на локальном обратном прокси или туннеле.',
  transitCdnHost: 'CDN / Edge-хост транзита',
  transitCdnHostPlaceholder: 'cdn-transit.example.com',
  transitCdnHostHint:
    'Опциональный домен или публичный IP, к которому подключаются предыдущие узлы вместо прямого IP.',
  transitCdnPort: 'CDN / Edge-порт транзита',
  transitCdnPortHint:
    'Внешний порт для входящего транзита (по умолчанию 443 в режиме None или порт транзита).',
} as const;
