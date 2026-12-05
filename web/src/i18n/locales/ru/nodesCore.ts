import type { DeepStringify } from '../../types';
import type { nodesCoreEn } from '../en/nodesCore';

export const nodesCoreRu = {
  coreTab: {
    configHashLabel: 'Конфиг',
    hostBinariesLabel: 'Бинарники на хосте',
    deactivateCore: 'Деактивировать ядро',
    deactivateConfirmTitle: 'Деактивировать ядро на {{name}}?',
    deactivateConfirmDescription:
      'Остановит активное прокси-ядро ({{core}}) на агенте и переведёт узел в режим агента (core_type: none). Сбор телеметрии хоста продолжится.',
    deactivateConfirmAction: 'Деактивировать ядро',
    deactivatedTitle: 'Ядро деактивировано',
    deactivatedDescription: 'Узел {{name}} переведён в режим агента.',
    cannotDeactivateTitle: 'Невозможно деактивировать ядро · Конфликт 409',
    cannotDeactivateDescription: 'Активные цепочки блокируют деактивацию прокси-ядра: {{reason}}',
  },
  coreSetup: {
    title: 'Выберите прокси-ядро для активации',
    subtitle:
      'Хост подключён в режиме агента без активного ядра. Выберите драйвер ядра, чтобы активировать его на агенте и перейти к настройке.',
    xrayTitle: 'Xray (VLESS)',
    xraySummary:
      'Терминация клиентских соединений (REALITY / XHTTP / Vision), многохоповый транзит и учёт трафика.',
    haproxyTitle: 'HAProxy (L4)',
    haproxySummary:
      'Высокопроизводительный L4 TCP/TLS SNI-passthrough релей для входных узлов перед выходными Xray-узлами.',
    activateAndConfigure: 'Активировать и настроить',
    activating: 'Активация…',
    installedBadge: 'Установлено · {{version}}',
    installedNoVersion: 'Установлено на хосте',
    notInstalledBadge: 'Не установлено на хосте',
    unknownBadge: 'Ещё не определено',
    notInstalledHint: 'Бинарный файл не обнаружен агентом. Активация может завершиться ошибкой до установки.',
  },
  coreDriver: {
    label: 'Драйвер ядра:',
    ariaLabel: 'Драйвер ядра узла',
    noneOption: 'Нет',
    xrayOption: 'Xray (VLESS)',
    haproxyOption: 'HAProxy (L4)',
    confirmTitle: 'Сменить драйвер ядра на {{name}} ({{target}})?',
    confirmDescription: 'Сбросит старые настройки ядра, пересоберёт конфиг ({{target}}) и применит на узле.',
    confirmDisableDescription:
      'Остановит активное прокси-ядро на агенте и переведёт узел в режим агента (core_type: none). Сбор телеметрии хоста продолжится.',
    confirmNotInstalledWarning:
      'Предупреждение: {{target}} не обнаружен среди установленных ядер агента. Переключение может завершиться ошибкой конфликта до установки.',
    confirmAction: 'Сменить драйвер ядра',
    switchedTitle: 'Драйвер ядра изменён',
    switchedDescription: 'Узел {{name}} переключён на {{target}}.',
    conflictTitle: 'Невозможно сменить драйвер ядра · Конфликт 409',
    conflictDescription: 'Активные цепочки блокируют переход на {{target}}: {{reason}}',
    unavailableDescription: 'Агент не может активировать {{target}}: {{reason}}',
    switchFailedTitle: 'Не удалось сменить драйвер ядра',
    switchFailedFallback: 'Ошибка обновления драйвера ядра.',
  },
} as const satisfies DeepStringify<typeof nodesCoreEn>;
