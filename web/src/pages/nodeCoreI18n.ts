import type { Lang } from "../i18n";

export interface NodeCoreMessages {
  status: {
    inSync: string;
    outOfSync: string;
    modifiedDraft: string;
    renderedHash: string;
    deployedHash: string;
    configModeLabel: string;
    modeManaged: string;
    modeTemplate: string;
    modeRaw: string;
    dryRunValidate: string;
    validating: string;
    diffAction: string;
    saveApply: string;
    saving: string;
    resetAction: string;
    resetting: string;
    refreshSnapshot: string;
    loadingConfig: string;
    loadError: string;
    deployedFetchNote: string;
    saveSuccess: string;
    saveApplyWarning: string;
    saveError: string;
    resetSuccess: string;
    resetError: string;
    resetConfirmTitle: string;
    resetConfirmMessage: string;
    resetConfirmButton: string;
    validateOk: string;
    validateOkWithAgent: string;
    validateFailed: string;
    validateWarnings: string;
    validateErrorReq: string;
    invalidJsonBeforeSave: string;
  };
  tabs: {
    ariaLabel: string;
    formTab: string;
    editorTab: string;
  };
  xray: {
    transportSection: string;
    transportSectionSub: string;
    clientTransport: string;
    transitTransport: string;
    clientFingerprint: string;
    chromeWarningTitle: string;
    chromeWarningBody: string;
    spiderX: string;
    xhttpPath: string;
    xhttpMode: string;
    xPaddingBytes: string;
    wsPath: string;
    wsHost: string;
    grpcServiceName: string;
    httpupgradePath: string;
    httpupgradeHost: string;
    realitySection: string;
    realitySectionSub: string;
    realityMode: string;
    realitySelfSteal: string;
    realityExternal: string;
    realitySni: string;
    realityDest: string;
    coverTlsPort: string;
    shortIds: string;
    shortIdsHint: string;
    exitSniMux: string;
    directPort: string;
    transitPort: string;
    generateKeypair: string;
    generatingKeypair: string;
    keygenSuccess: string;
    keygenError: string;
    generatedPublicKey: string;
    generatedShortId: string;
    generatedKeyHint: string;
    applyKeysToNode: string;
    applyingKeys: string;
    applyKeysSuccess: string;
    applyKeysError: string;
    keepaliveSection: string;
    keepaliveSectionSub: string;
    xmuxKeepAlivePeriod: string;
    xmuxMaxConcurrency: string;
    xmuxMaxConnections: string;
    sockoptKeepAliveInterval: string;
    sockoptTcpFastOpen: string;
    sockoptAcceptProxyProtocol: string;
    routingSection: string;
    routingSectionSub: string;
    domainStrategy: string;
    sniffingEnabled: string;
    sniffingDestOverride: string;
    sniffingRouteOnly: string;
    blockPrivateIps: string;
  };
  haproxy: {
    frontendsSection: string;
    frontendsSectionSub: string;
    bindIpv4: string;
    bindIpv6: string;
    bindAtLeastOneWarn: string;
    defaultListenPort: string;
    routingSection: string;
    routingSectionSub: string;
    sniRoutingMode: string;
    sniAuto: string;
    sniAlways: string;
    sniOff: string;
    sendProxyV2: string;
    tcpka: string;
    spliceAuto: string;
    dontlognull: string;
    tcplog: string;
    activeRoutesTitle: string;
    activeRoutesEmpty: string;
    colChain: string;
    colEntryPort: string;
    colDownstreamSni: string;
    colTarget: string;
    sniDirectPassthrough: string;
    limitsSection: string;
    limitsSectionSub: string;
    maxconn: string;
    timeoutConnectMs: string;
    timeoutClientSec: string;
    timeoutServerSec: string;
    timeoutTunnelSec: string;
  };
  generic: {
    dynamicSectionTitle: string;
    dynamicSectionSub: string;
    noFieldsHint: string;
  };
  editor: {
    viewEditor: string;
    viewRendered: string;
    viewDeployed: string;
    viewDiff: string;
    formatJson: string;
    loadFromRendered: string;
    copyConfig: string;
    copied: string;
    refreshPreview: string;
    previewing: string;
    secretsMaskedBadge: string;
    secretsRevealedBadge: string;
    revealSecrets: string;
    revealingSecrets: string;
    maskSecrets: string;
    jsonValid: string;
    jsonInvalid: string;
    jsonBannerFormFallback: string;
    managedLabel: string;
    templateLabel: string;
    rawLabel: string;
    renderedLabel: string;
    deployedLabel: string;
    deployedUnavailable: string;
    templateEmptyHint: string;
  };
  diff: {
    deployedHeading: string;
    renderedHeading: string;
    unifiedMode: string;
    sideBySideMode: string;
    identicalMessage: string;
    emptyDeployedNotice: string;
    addedLabel: string;
    removedLabel: string;
  };
  common: {
    auto: string;
    enabled: string;
    disabled: string;
    modeAutoLabel: string;
    modeTrueLabel: string;
    modeFalseLabel: string;
  };
}

const EN_MESSAGES: NodeCoreMessages = {
  status: {
    inSync: "In sync",
    outOfSync: "Out of sync",
    modifiedDraft: "Unsaved changes",
    renderedHash: "Rendered",
    deployedHash: "Deployed",
    configModeLabel: "Config mode",
    modeManaged: "Managed",
    modeTemplate: "Template",
    modeRaw: "Raw",
    dryRunValidate: "Dry-run Validate",
    validating: "Validating...",
    diffAction: "Diff",
    saveApply: "Save & Apply",
    saving: "Applying...",
    resetAction: "Reset to Auto-Generation",
    resetting: "Resetting...",
    refreshSnapshot: "Refresh",
    loadingConfig: "Loading core configuration...",
    loadError: "Failed to load node core configuration",
    deployedFetchNote: "Agent deployed config note",
    saveSuccess: "Core configuration saved and applied.",
    saveApplyWarning: "Configuration saved, but agent apply reported an error",
    saveError: "Failed to save core configuration",
    resetSuccess: "Node configuration reset to managed auto-generation.",
    resetError: "Failed to reset node configuration",
    resetConfirmTitle: "Reset to Auto-Generation",
    resetConfirmMessage:
      "Switch this node back to managed mode, clear any custom config template, and apply the generated configuration to the agent?",
    resetConfirmButton: "Reset & Apply",
    validateOk: "Configuration is valid.",
    validateOkWithAgent: "Configuration and agent dry-run validation succeeded.",
    validateFailed: "Configuration validation failed",
    validateWarnings: "Validation warnings",
    validateErrorReq: "Validation request failed",
    invalidJsonBeforeSave: "Fix JSON syntax errors before saving."
  },
  tabs: {
    ariaLabel: "Node core configuration sections",
    formTab: "Configuration Form",
    editorTab: "Config & Template (JSON / Config)"
  },
  xray: {
    transportSection: "Transport & Client",
    transportSectionSub: "Client inbound, hop transit transport, and uTLS fingerprint",
    clientTransport: "Client Transport",
    transitTransport: "Transit Transport",
    clientFingerprint: "uTLS Fingerprint",
    chromeWarningTitle: "Chrome fingerprint DPI / SNI fragmentation risk",
    chromeWarningBody:
      "Chrome enables X25519MLKEM768 post-quantum key shares in ClientHello, inflating packet size across multiple TCP segments and increasing DPI/SNI fragmentation blocking risk. Firefox is recommended as the default.",
    spiderX: "SpiderX Path",
    xhttpPath: "XHTTP Path",
    xhttpMode: "XHTTP Mode",
    xPaddingBytes: "XHTTP Padding Bytes",
    wsPath: "WebSocket Path",
    wsHost: "WebSocket Host",
    grpcServiceName: "gRPC Service Name",
    httpupgradePath: "HTTPUpgrade Path",
    httpupgradeHost: "HTTPUpgrade Host",
    realitySection: "REALITY & Ports",
    realitySectionSub: "Stealth TLS camouflage, SNI target, short IDs, and X25519 keys",
    realityMode: "REALITY Mode",
    realitySelfSteal: "Self-steal (local cover site)",
    realityExternal: "External destination",
    realitySni: "REALITY SNI",
    realityDest: "REALITY Destination",
    coverTlsPort: "Cover TLS Port",
    shortIds: "Short IDs",
    shortIdsHint: "Comma-separated hex strings (e.g. 01020304, a1b2c3d4)",
    exitSniMux: "Behind SNI Mux (exit_sni_mux)",
    directPort: "Direct Port",
    transitPort: "Transit Port",
    generateKeypair: "Generate X25519 Keypair",
    generatingKeypair: "Generating...",
    keygenSuccess: "Generated X25519 keypair and appended Short ID.",
    keygenError: "Failed to generate X25519 keypair",
    generatedPublicKey: "Public Key",
    generatedShortId: "Short ID",
    generatedKeyHint:
      "Short ID was added to core_config. Apply keys to the node record to persist the X25519 private/public keypair.",
    applyKeysToNode: "Apply keys to node",
    applyingKeys: "Saving keys...",
    applyKeysSuccess: "X25519 REALITY keys saved to node.",
    applyKeysError: "Failed to save X25519 keys to node",
    keepaliveSection: "Keepalive, XMux & Sockopt",
    keepaliveSectionSub: "XHTTP stream pooling, TCP keepalive, and PROXY protocol",
    xmuxKeepAlivePeriod: "XMux hKeepAlivePeriod (s)",
    xmuxMaxConcurrency: "XMux maxConcurrency",
    xmuxMaxConnections: "XMux maxConnections",
    sockoptKeepAliveInterval: "TCP KeepAlive Interval (s)",
    sockoptTcpFastOpen: "TCP Fast Open (TFO)",
    sockoptAcceptProxyProtocol: "Accept PROXY Protocol",
    routingSection: "Routing & Sniffing",
    routingSectionSub: "DNS domain resolution strategy, traffic sniffing, and CIDR guards",
    domainStrategy: "Domain Strategy",
    sniffingEnabled: "Sniffing Enabled",
    sniffingDestOverride: "Sniffing destOverride",
    sniffingRouteOnly: "Sniffing routeOnly",
    blockPrivateIps: "Block Private IPs"
  },
  haproxy: {
    frontendsSection: "Frontends & Listeners",
    frontendsSectionSub: "IPv4/IPv6 dual-stack binding and default L4 listener port",
    bindIpv4: "Bind IPv4 (0.0.0.0)",
    bindIpv6: "Bind IPv6 (::: v6only)",
    bindAtLeastOneWarn: "At least one of IPv4 or IPv6 bind must remain enabled.",
    defaultListenPort: "Default Listen Port",
    routingSection: "Routing, Protocol & Active Routes",
    routingSectionSub: "L4 TLS SNI inspection, PROXY v2, TCP options, and live chain routes",
    sniRoutingMode: "SNI Routing Mode",
    sniAuto: "Auto (inspect when >1 chain shares port)",
    sniAlways: "Always inspect SNI",
    sniOff: "Off (single-route raw TCP)",
    sendProxyV2: "Send PROXY protocol v2",
    tcpka: "TCP Keepalive (option tcpka)",
    spliceAuto: "Kernel Splice (option splice-auto)",
    dontlognull: "Skip Null Probes (option dontlognull)",
    tcplog: "TCP Logging (option tcplog)",
    activeRoutesTitle: "Active Chain Routes through HAProxy",
    activeRoutesEmpty: "No enabled chains currently traverse this HAProxy node.",
    colChain: "Chain",
    colEntryPort: "Entry Port",
    colDownstreamSni: "Downstream SNI",
    colTarget: "Target Node / Family",
    sniDirectPassthrough: "Passthrough (no SNI match)",
    limitsSection: "Limits & Timeouts",
    limitsSectionSub: "Connection concurrency ceiling and TCP/tunnel timers",
    maxconn: "Max Connections (maxconn)",
    timeoutConnectMs: "Connect Timeout (ms)",
    timeoutClientSec: "Client Timeout (s)",
    timeoutServerSec: "Server Timeout (s)",
    timeoutTunnelSec: "Tunnel Timeout (s)"
  },
  generic: {
    dynamicSectionTitle: "Core Configuration Fields",
    dynamicSectionSub: "Dynamic fields reported by core specification",
    noFieldsHint: "No form fields declared for this core type. Edit JSON/template directly."
  },
  editor: {
    viewEditor: "Editable Template / JSON",
    viewRendered: "Rendered Core Config",
    viewDeployed: "Deployed on Agent",
    viewDiff: "Diff",
    formatJson: "Format JSON",
    loadFromRendered: "Load from Rendered",
    copyConfig: "Copy",
    copied: "Copied",
    refreshPreview: "Refresh Preview",
    previewing: "Previewing...",
    secretsMaskedBadge: "Secrets masked",
    secretsRevealedBadge: "Secrets revealed",
    revealSecrets: "Reveal secrets",
    revealingSecrets: "Revealing...",
    maskSecrets: "Mask secrets",
    jsonValid: "Valid JSON",
    jsonInvalid: "Invalid JSON",
    jsonBannerFormFallback:
      "The JSON draft currently has syntax errors. The form shows the last valid values until JSON syntax is fixed.",
    managedLabel: "Structured core_config (JSON)",
    templateLabel: "Template overrides (JSON)",
    rawLabel: "Raw core config",
    renderedLabel: "Rendered wire configuration",
    deployedLabel: "Currently deployed on agent",
    deployedUnavailable: "Deployed configuration is unavailable from the agent.",
    templateEmptyHint:
      "Enter JSON overrides or click “Load from Rendered” to start from the generated config."
  },
  diff: {
    deployedHeading: "Deployed on Agent",
    renderedHeading: "Rendered Core Config",
    unifiedMode: "Unified",
    sideBySideMode: "Side-by-Side",
    identicalMessage: "Rendered configuration matches deployed agent configuration.",
    emptyDeployedNotice:
      "Agent has no deployed configuration snapshot; showing full additions.",
    addedLabel: "added",
    removedLabel: "removed"
  },
  common: {
    auto: "Auto",
    enabled: "Enabled",
    disabled: "Disabled",
    modeAutoLabel: "auto",
    modeTrueLabel: "true (enabled)",
    modeFalseLabel: "false (disabled)"
  }
};

const RU_MESSAGES: NodeCoreMessages = {
  status: {
    inSync: "Синхронизировано",
    outOfSync: "Рассинхронизировано",
    modifiedDraft: "Несохранённые правки",
    renderedHash: "Рендер",
    deployedHash: "На агенте",
    configModeLabel: "Режим конфига",
    modeManaged: "Managed",
    modeTemplate: "Template",
    modeRaw: "Raw",
    dryRunValidate: "Dry-run проверка",
    validating: "Проверка...",
    diffAction: "Diff",
    saveApply: "Сохранить и применить",
    saving: "Применение...",
    resetAction: "Сбросить к автогенерации",
    resetting: "Сброс...",
    refreshSnapshot: "Обновить",
    loadingConfig: "Загрузка конфигурации ядра...",
    loadError: "Не удалось загрузить конфигурацию ядра ноды",
    deployedFetchNote: "Статус конфига с агента",
    saveSuccess: "Конфигурация ядра сохранена и применена.",
    saveApplyWarning: "Конфигурация сохранена, но применение на агенте завершилось ошибкой",
    saveError: "Не удалось сохранить конфигурацию ядра",
    resetSuccess: "Конфигурация ноды сброшена на управляемую автогенерацию.",
    resetError: "Не удалось сбросить конфигурацию ноды",
    resetConfirmTitle: "Сбросить к автогенерации",
    resetConfirmMessage:
      "Перевести ноду обратно в режим managed, очистить пользовательский шаблон и применить сгенерированный конфиг на агенте?",
    resetConfirmButton: "Сбросить и применить",
    validateOk: "Конфигурация валидна.",
    validateOkWithAgent: "Локальная проверка и dry-run на агенте прошли успешно.",
    validateFailed: "Ошибка валидации конфигурации",
    validateWarnings: "Предупреждения валидации",
    validateErrorReq: "Не удалось выполнить проверку",
    invalidJsonBeforeSave: "Исправьте синтаксические ошибки JSON перед сохранением."
  },
  tabs: {
    ariaLabel: "Разделы конфигурации ядра ноды",
    formTab: "Форма настройки",
    editorTab: "Конфиг и шаблон (JSON / Config)"
  },
  xray: {
    transportSection: "Транспорт и клиент",
    transportSectionSub: "Клиентский inbound, транзитный транспорт и uTLS-отпечаток",
    clientTransport: "Клиентский транспорт",
    transitTransport: "Транзитный транспорт",
    clientFingerprint: "uTLS-отпечаток",
    chromeWarningTitle: "Риск DPI и фрагментации SNI при выборе Chrome",
    chromeWarningBody:
      "Chrome добавляет постквантовый обмен ключами X25519MLKEM768 в ClientHello, из-за чего пакет превышает MTU и фрагментируется по TCP — это повышает риск блокировки по DPI/SNI. По умолчанию рекомендуется firefox.",
    spiderX: "SpiderX Path",
    xhttpPath: "XHTTP Path",
    xhttpMode: "XHTTP Mode",
    xPaddingBytes: "XHTTP Padding Bytes",
    wsPath: "WebSocket Path",
    wsHost: "WebSocket Host",
    grpcServiceName: "gRPC Service Name",
    httpupgradePath: "HTTPUpgrade Path",
    httpupgradeHost: "HTTPUpgrade Host",
    realitySection: "REALITY и порты",
    realitySectionSub: "Маскировка TLS, целевой SNI, short IDs и ключи X25519",
    realityMode: "Режим REALITY",
    realitySelfSteal: "Self-steal (локальный сайт-прикрытие)",
    realityExternal: "Внешний узел (External)",
    realitySni: "REALITY SNI",
    realityDest: "REALITY Destination",
    coverTlsPort: "Cover TLS Port",
    shortIds: "Short IDs",
    shortIdsHint: "Hex-строки через запятую (например, 01020304, a1b2c3d4)",
    exitSniMux: "За SNI Mux (exit_sni_mux)",
    directPort: "Direct Port",
    transitPort: "Transit Port",
    generateKeypair: "Сгенерировать X25519 ключи",
    generatingKeypair: "Генерация...",
    keygenSuccess: "Пара ключей X25519 сгенерирована, Short ID добавлен.",
    keygenError: "Не удалось сгенерировать ключи X25519",
    generatedPublicKey: "Публичный ключ",
    generatedShortId: "Short ID",
    generatedKeyHint:
      "Short ID добавлен в core_config. Нажмите «Применить ключи к ноде», чтобы сохранить пару X25519 на ноде.",
    applyKeysToNode: "Применить ключи к ноде",
    applyingKeys: "Сохранение ключей...",
    applyKeysSuccess: "Ключи X25519 REALITY сохранены на ноде.",
    applyKeysError: "Не удалось сохранить ключи X25519 на ноде",
    keepaliveSection: "Keepalive, XMux и Sockopt",
    keepaliveSectionSub: "Пул потоков XHTTP, TCP keepalive и PROXY protocol",
    xmuxKeepAlivePeriod: "XMux hKeepAlivePeriod (с)",
    xmuxMaxConcurrency: "XMux maxConcurrency",
    xmuxMaxConnections: "XMux maxConnections",
    sockoptKeepAliveInterval: "TCP KeepAlive Interval (с)",
    sockoptTcpFastOpen: "TCP Fast Open (TFO)",
    sockoptAcceptProxyProtocol: "Принимать PROXY Protocol",
    routingSection: "Маршрутизация и Sniffing",
    routingSectionSub: "Стратегия доменов, инспекция протоколов и защита приватных подсетей",
    domainStrategy: "Стратегия доменов (domain_strategy)",
    sniffingEnabled: "Sniffing",
    sniffingDestOverride: "Sniffing destOverride",
    sniffingRouteOnly: "Sniffing routeOnly",
    blockPrivateIps: "Блокировка приватных IP"
  },
  haproxy: {
    frontendsSection: "Фронтенды и слушатели",
    frontendsSectionSub: "Привязка IPv4/IPv6 и порт L4-прослушивания по умолчанию",
    bindIpv4: "Слушать IPv4 (0.0.0.0)",
    bindIpv6: "Слушать IPv6 (::: v6only)",
    bindAtLeastOneWarn: "Должен быть включён хотя бы один адрес привязки (IPv4 или IPv6).",
    defaultListenPort: "Порт по умолчанию",
    routingSection: "Маршрутизация, протокол и активные маршруты",
    routingSectionSub: "L4 SNI-маршрутизация, PROXY v2, опции TCP и активные цепочки",
    sniRoutingMode: "Режим SNI-маршрутизации",
    sniAuto: "Auto (SNI при >1 цепочке на порту)",
    sniAlways: "Always (всегда по SNI)",
    sniOff: "Off (прямой TCP без SNI)",
    sendProxyV2: "Передавать PROXY protocol v2",
    tcpka: "TCP Keepalive (option tcpka)",
    spliceAuto: "Kernel Splice (option splice-auto)",
    dontlognull: "Не логировать пустые проверки (dontlognull)",
    tcplog: "TCP-логирование (option tcplog)",
    activeRoutesTitle: "Активные маршруты цепочек через HAProxy",
    activeRoutesEmpty: "Нет активных цепочек, проходящих через эту HAProxy-ноду.",
    colChain: "Цепочка",
    colEntryPort: "Входной порт",
    colDownstreamSni: "Downstream SNI",
    colTarget: "Целевая нода / семейство",
    sniDirectPassthrough: "Прямой passthrough (без SNI)",
    limitsSection: "Лимиты и таймауты",
    limitsSectionSub: "Максимальное число соединений и таймауты L4-туннелей",
    maxconn: "Максимум соединений (maxconn)",
    timeoutConnectMs: "Таймаут подключения (мс)",
    timeoutClientSec: "Таймаут клиента (с)",
    timeoutServerSec: "Таймаут сервера (с)",
    timeoutTunnelSec: "Таймаут туннеля (с)"
  },
  generic: {
    dynamicSectionTitle: "Параметры конфигурации ядра",
    dynamicSectionSub: "Поля из спецификации зарегистрированного ядра",
    noFieldsHint:
      "Для этого типа ядра нет декларативных полей формы. Используйте редактор JSON/конфига."
  },
  editor: {
    viewEditor: "Редактируемый шаблон / JSON",
    viewRendered: "Рендер конфига",
    viewDeployed: "На агенте",
    viewDiff: "Diff",
    formatJson: "Форматировать JSON",
    loadFromRendered: "Загрузить из рендера",
    copyConfig: "Копировать",
    copied: "Скопировано",
    refreshPreview: "Обновить предпросмотр",
    previewing: "Предпросмотр...",
    secretsMaskedBadge: "Секреты скрыты",
    secretsRevealedBadge: "Секреты раскрыты",
    revealSecrets: "Показать секреты",
    revealingSecrets: "Загрузка...",
    maskSecrets: "Скрыть секреты",
    jsonValid: "JSON валиден",
    jsonInvalid: "Ошибка JSON",
    jsonBannerFormFallback:
      "В черновике JSON есть синтаксические ошибки. В форме отображаются последние валидные значения до исправления JSON.",
    managedLabel: "Структурированный core_config (JSON)",
    templateLabel: "Переопределения шаблона (JSON)",
    rawLabel: "Сырой конфиг ядра",
    renderedLabel: "Сгенерированный конфиг ядра",
    deployedLabel: "Развёрнутый конфиг на агенте",
    deployedUnavailable: "Конфигурация с агента недоступна.",
    templateEmptyHint:
      "Введите JSON-переопределения или нажмите «Загрузить из рендера» для создания основы."
  },
  diff: {
    deployedHeading: "На агенте",
    renderedHeading: "Сгенерированный конфиг",
    unifiedMode: "Unified",
    sideBySideMode: "Рядом (Split)",
    identicalMessage: "Сгенерированный конфиг полностью совпадает с конфигом на агенте.",
    emptyDeployedNotice: "Снимок развёрнутого конфига отсутствует; показан полный вывод.",
    addedLabel: "добавлено",
    removedLabel: "удалено"
  },
  common: {
    auto: "Auto",
    enabled: "Включено",
    disabled: "Выключено",
    modeAutoLabel: "auto",
    modeTrueLabel: "true (вкл)",
    modeFalseLabel: "false (выкл)"
  }
};

export function getNodeCoreMessages(lang: Lang): NodeCoreMessages {
  return lang === "ru" ? RU_MESSAGES : EN_MESSAGES;
}
