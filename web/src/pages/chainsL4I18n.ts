import { useI18n, type Lang } from "../i18n";

const chainsL4En = {
  coreHaproxyBadge: "HAProxy L4",
  coreXrayBadge: "Xray VLESS",
  coreUnknownBadge: "{{core}}",
  hopExitBadge: "Terminating",
  recommendedShort: "Recommended",
  recommendedIpv6Pill: "IPv6 · Recommended",
  recommendedIpv6Hint:
    "IPv6 is recommended for HAProxy L4 passthrough (IPv4 and wg0 remain available).",
  recommendedIpv6AutoNotice: "Transit after HAProxy L4 hop defaulted to recommended IPv6.",
  l4PassthroughNotice:
    'L4 Passthrough: VLESS/REALITY encryption and traffic accounting run on hop "{{exit}}" (#{{index}}).',
  l4PassthroughTableBadge: "L4 Passthrough -> {{exit}}",
  l4TcpSubmeta: "L4 TCP",
  errNoTerminatingXray:
    "Chain requires at least one Xray VLESS terminating hop; HAProxy L4 nodes cannot terminate client traffic alone.",
  errFinishOnHaproxy:
    'Chain cannot finish on HAProxy L4 hop "{{node}}"; the exit node must be a terminating Xray VLESS hop.',
  errHaproxyAfterTerminating:
    'HAProxy L4 hop "{{node}}" cannot be placed after Xray terminating hop "{{exit}}".',
  errGatewayDirectlyAfterHaproxy:
    'External gateway hop #{{gwIndex}} cannot directly follow HAProxy L4 hop "{{node}}" without an Xray terminating hop.',
  hopTileInvalidFinishHaproxy: "Cannot finish chain on HAProxy L4",
  hopTileInvalidAfterTerminating: "HAProxy L4 cannot follow Xray terminating hop",
  hopTileInvalidBeforeGateway: "Cannot connect HAProxy L4 directly to an external gateway"
} as const;

export type ChainsL4Key = keyof typeof chainsL4En;

const chainsL4Ru: Record<ChainsL4Key, string> = {
  coreHaproxyBadge: "HAProxy L4",
  coreXrayBadge: "Xray VLESS",
  coreUnknownBadge: "{{core}}",
  hopExitBadge: "Терминация",
  recommendedShort: "Рекомендуется",
  recommendedIpv6Pill: "IPv6 · Рекомендуется",
  recommendedIpv6Hint:
    "Для HAProxy L4 passthrough рекомендуется IPv6 (IPv4 и wg0 остаются доступны).",
  recommendedIpv6AutoNotice:
    "Транзит после узла HAProxy L4 по умолчанию переключён на рекомендуемый IPv6.",
  l4PassthroughNotice:
    "L4 Passthrough: шифрование VLESS/REALITY и учёт трафика выполняются на узле «{{exit}}» (#{{index}}).",
  l4PassthroughTableBadge: "L4 Passthrough -> {{exit}}",
  l4TcpSubmeta: "L4 TCP",
  errNoTerminatingXray:
    "Цепочка должна содержать хотя бы один терминирующий узел Xray VLESS; узлы HAProxy L4 не могут самостоятельно терминировать клиентский трафик.",
  errFinishOnHaproxy:
    "Цепочка не может завершаться на узле HAProxy L4 «{{node}}»; выходной узел должен быть терминирующим узлом Xray VLESS.",
  errHaproxyAfterTerminating:
    "Узел HAProxy L4 «{{node}}» нельзя размещать после терминирующего узла Xray «{{exit}}».",
  errGatewayDirectlyAfterHaproxy:
    "Внешний шлюз #{{gwIndex}} нельзя размещать сразу после узла HAProxy L4 «{{node}}» без терминирующего узла Xray.",
  hopTileInvalidFinishHaproxy: "Нельзя завершать цепочку на HAProxy L4",
  hopTileInvalidAfterTerminating: "HAProxy L4 нельзя ставить после терминирующего Xray",
  hopTileInvalidBeforeGateway: "Нельзя подключать HAProxy L4 напрямую ко внешнему шлюзу"
};

const CHAINS_L4_DICTS: Record<Lang, Record<ChainsL4Key, string>> = {
  en: chainsL4En,
  ru: chainsL4Ru
};

export function translateChainsL4(
  lang: Lang,
  key: ChainsL4Key,
  vars?: Record<string, string | number>
): string {
  const dict = CHAINS_L4_DICTS[lang] ?? CHAINS_L4_DICTS.en;
  let text = dict[key] ?? CHAINS_L4_DICTS.en[key];
  if (!vars) {
    return text;
  }
  for (const [k, v] of Object.entries(vars)) {
    text = text.replaceAll(`{{${k}}}`, String(v));
  }
  return text;
}

export function useChainsL4I18n(): {
  lang: Lang;
  tL4: (key: ChainsL4Key, vars?: Record<string, string | number>) => string;
} {
  const { lang } = useI18n();
  return {
    lang,
    tL4: (key, vars) => translateChainsL4(lang, key, vars)
  };
}
