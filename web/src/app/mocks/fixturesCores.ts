import type { Schemas } from '@/api/types';

export const MOCK_CORES: Schemas['CoreSpecDTO'][] = [
  {
    type: 'xray',
    display_name: 'Xray (VLESS)',
    config_format: 'json',
    template_format: 'json',
    default_config: {
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      direct_port: 8443,
      transit_port: 8444,
    },
    capabilities: {
      supports_client_termination: true,
      supports_graceful_reload: true,
      supports_l4_passthrough: false,
      supports_live_user_sync: true,
      supports_raw_template: true,
      supports_traffic_stats: true,
    },
    fields: [
      {
        name: 'client_transport',
        label: 'Client Transport',
        type: 'string',
        default: 'xhttp',
        options: [
          { value: 'xhttp', label: 'XHTTP' },
          { value: 'vision', label: 'XTLS Vision' },
          { value: 'ws', label: 'WebSocket' },
          { value: 'grpc', label: 'gRPC' },
        ],
      },
      {
        name: 'transit_transport',
        label: 'Transit Transport',
        type: 'string',
        default: 'xhttp',
        options: [
          { value: 'xhttp', label: 'XHTTP' },
          { value: 'vision', label: 'XTLS Vision' },
        ],
      },
    ],
  },
  {
    type: 'haproxy',
    display_name: 'HAProxy (L4)',
    config_format: 'haproxy',
    template_format: 'haproxy',
    default_config: {
      sni_routing_mode: 'auto',
      send_proxy_v2: false,
      tcpka: true,
      splice_auto: true,
    },
    capabilities: {
      supports_client_termination: false,
      supports_graceful_reload: true,
      supports_l4_passthrough: true,
      supports_live_user_sync: false,
      supports_raw_template: true,
      supports_traffic_stats: false,
    },
    fields: [
      {
        name: 'sni_routing_mode',
        label: 'SNI Routing Mode',
        type: 'string',
        default: 'auto',
        options: [
          { value: 'auto', label: 'Auto' },
          { value: 'always', label: 'Always' },
          { value: 'off', label: 'Off' },
        ],
      },
      {
        name: 'tcpka',
        label: 'TCP Keepalive',
        type: 'boolean',
        default: true,
      },
    ],
  },
  {
    type: 'singbox',
    display_name: 'sing-box (Hysteria2 / TUIC / AnyTLS / VLESS)',
    config_format: 'json',
    template_format: 'json',
    default_config: {
      log_level: 'warn',
      transit_port: 8444,
      transit_transport: 'vision',
      transit_ws_path: '/transit-ws',
      transit_grpc_service_name: 'transit-grpc',
      domain_strategy: 'auto',
      block_private_ips: 'auto',
      sniff: true,
      client_inbounds: [],
    },
    capabilities: {
      supports_client_termination: true,
      supports_graceful_reload: true,
      supports_l4_passthrough: false,
      supports_live_user_sync: false,
      supports_raw_template: true,
      supports_traffic_stats: true,
    },
    fields: [
      {
        name: 'transit_transport',
        label: 'Transit Transport',
        type: 'string',
        default: 'vision',
        options: [
          { value: 'vision', label: 'VLESS Vision' },
          { value: 'ws', label: 'WebSocket' },
          { value: 'grpc', label: 'gRPC' },
        ],
      },
      { name: 'transit_port', label: 'Transit Port', type: 'integer', default: 8444 },
      { name: 'sniff', label: 'Sniff Connections', type: 'boolean', default: true },
    ],
  },
];
