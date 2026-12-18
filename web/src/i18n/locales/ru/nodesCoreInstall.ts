import type { DeepStringify } from '../../types';
import type { nodesCoreInstallEn } from '../en/nodesCoreInstall';

export const nodesCoreInstallRu = {
  installXray: 'Установить Xray',
  upgradeReinstallXray: 'Обновить / Переустановить Xray',
  installSingbox: 'Установить sing-box',
  upgradeReinstallSingbox: 'Обновить / Переустановить sing-box',
  managedByAgent: 'Управляется агентом',
  agentOwnedBadge: 'waygate-agent',
  haproxySystemPackage: 'Управляется системным пакетом ОС',
  haproxySystemPackageShort: 'Системный пакет',
  dialog: {
    installTitle: 'Установка Xray на {{name}}',
    upgradeTitle: 'Обновление / переустановка Xray на {{name}}',
    singboxInstallTitle: 'Установка sing-box на {{name}}',
    singboxUpgradeTitle: 'Обновление / переустановка sing-box на {{name}}',
    description:
      'Загружает бинарный файл Xray с проверкой SHA-256, атомарной заменой и автоматическим откатом при ошибке.',
    singboxDescription:
      'Загружает релизный архив sing-box с проверкой SHA-256, атомарной заменой и автоматическим откатом при ошибке.',
    currentVersionLabel: 'Текущий бинарник:',
    notInstalledValue: 'Не установлен',
    versionLabel: 'Версия Xray',
    singboxVersionLabel: 'Версия sing-box',
    versionPlaceholder: 'v25.5.1',
    singboxVersionPlaceholder: '1.12.0',
    versionHelper: 'Строгий тег версии semver (например, v25.5.1).',
    singboxVersionHelper: 'Строгий номер версии semver (например, 1.12.0).',
    sha256Label: 'SHA-256 артефакта',
    sha256Placeholder: '64 шестнадцатеричных символа SHA-256',
    sha256Helper: 'Обязательная 64-символьная hex-контрольная сумма SHA-256 релизного архива или бинарника.',
    deliveryLabel: 'Режим доставки',
    deliveryAriaLabel: 'Режим доставки бинарника Xray',
    deliveryDirect: 'Напрямую на узле',
    deliveryProxyViaCp: 'Через Control Plane',
    deliveryDirectHelper: 'Агент узла напрямую скачивает релиз с GitHub по HTTPS из allowlist.',
    deliveryProxyHelper: 'Control Plane скачивает архив, проверяет SHA-256 и передаёт его агенту по mTLS.',
    sourceUrlLabel: 'Переопределение URL релиза',
    sourceUrlOptional: 'Необязательно',
    sourceUrlPlaceholder: 'https://github.com/XTLS/Xray-core/releases/download/v25.5.1/Xray-linux-64.zip',
    singboxSourceUrlPlaceholder:
      'https://github.com/SagerNet/sing-box/releases/download/v1.12.0/sing-box-1.12.0-linux-amd64.tar.gz',
    sourceUrlHelper:
      'Оставьте пустым для автоматического определения по версии и архитектуре узла (amd64/arm64). Разрешены только релизы XTLS/Xray-core на GitHub.',
    singboxSourceUrlHelper:
      'Оставьте пустым для автоматического определения по версии и архитектуре узла (amd64/arm64). Разрешены только релизы SagerNet/sing-box на GitHub.',
    reinstallLabel: 'Переустановить, даже если эта версия уже установлена',
    reinstallSameVersionHint:
      'Совпадает с текущей установленной версией ({{version}}). Включите «Переустановить» для перезаписи.',
    submitInstall: 'Установить Xray',
    submitUpgrade: 'Обновить / Переустановить Xray',
    submitting: 'Запуск установки…',
    enableReinstallAction: 'Включить переустановку',
  },
  validation: {
    versionRequired: 'Укажите версию Xray.',
    versionTooLong: 'Версия не должна превышать 64 символа.',
    versionInvalid: 'Версия должна соответствовать формату semver (например, v25.5.1).',
    sha256Required: 'Укажите контрольную сумму SHA-256.',
    sha256Invalid: 'SHA-256 должен состоять ровно из 64 шестнадцатеричных символов.',
    sourceUrlInvalid:
      'URL релиза должен начинаться с https://github.com/XTLS/Xray-core/releases/download/ без обхода пути.',
    singboxSourceUrlInvalid:
      'URL релиза должен начинаться с https://github.com/SagerNet/sing-box/releases/download/ без обхода пути.',
  },
  errors: {
    installInProgressTitle: 'Установка уже выполняется',
    installInProgressMessage:
      'На этом узле уже запущена задача установки Xray. Дождитесь её завершения перед запуском новой.',
    versionAlreadyInstalledTitle: 'Версия уже установлена',
    versionAlreadyInstalledMessage:
      'Эта версия Xray уже активна на узле. Включите опцию «Переустановить», чтобы перезаписать её.',
    sha256MismatchTitle: 'Несовпадение контрольной суммы SHA-256',
    sha256MismatchMessage: 'Загруженный артефакт не соответствует указанному SHA-256 и был отклонён.',
    unsupportedTitle: 'Установка не поддерживается агентом',
    unsupportedMessage:
      'Агент узла не поддерживает управляемую установку Xray. Сначала обновите waygate-agent.',
    payloadTooLargeTitle: 'Слишком большой артефакт',
    payloadTooLargeMessage: 'Размер артефакта превышает лимит безопасности 64 МиБ.',
    genericTitle: 'Не удалось запустить установку Xray',
    genericFallback: 'Не удалось запустить установку бинарника Xray на этом узле.',
  },
  stages: {
    downloading: 'Загрузка',
    verifying: 'Проверка SHA-256',
    testing: 'Проверка конфига',
    switching: 'Переключение',
    restarting: 'Перезапуск',
  },
  progress: {
    installingTitle: 'Установка Xray {{version}}',
    reinstallingTitle: 'Переустановка Xray {{version}}',
    installingGeneric: 'Установка бинарника Xray',
    reinstallingGeneric: 'Переустановка бинарника Xray',
    versionTransition: '{{previous}} → {{target}}',
    progressBarAria: 'Прогресс установки Xray',
    succeededTitle: 'Бинарник Xray обновлён',
    succeededInstalledMessage: 'Xray {{version}} успешно установлен и проверен на узле.',
    succeededUpgradedMessage: 'Xray обновлён с {{previous}} до {{version}} и проверен.',
    succeededReinstalledMessage: 'Xray {{version}} успешно переустановлен и проверен на узле.',
    succeededFallbackMessage: 'Установка бинарника Xray успешно завершена.',
    rolledBackTitle: 'Выполнен автоматический откат установки',
    rolledBackVersionMessage:
      'Новый бинарник не прошёл проверку; агент автоматически восстановил предыдущую версию {{previous}}.',
    rolledBackGenericMessage:
      'Новый бинарник не прошёл проверку; агент автоматически восстановил предыдущий бинарник.',
    failedTitle: 'Ошибка установки Xray',
    failedVersionMessage: 'Не удалось установить Xray {{version}}: {{error}}',
    failedGenericMessage: 'Ошибка установки бинарника Xray: {{error}}',
    failedNoDetail: 'Установка прервана агентом узла.',
  },
} as const satisfies DeepStringify<typeof nodesCoreInstallEn>;
