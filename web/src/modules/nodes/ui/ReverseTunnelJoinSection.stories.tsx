import type { Meta, StoryObj } from '@storybook/react-vite';
import { ReverseTunnelJoinSection } from './ReverseTunnelJoinSection';

const SAMPLE_CA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
const SAMPLE_CMD = `curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '${SAMPLE_CA}' --name 'edge-eu-01'`;
const SAMPLE_MANUAL_CMD = `WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '${SAMPLE_CA}' --name 'edge-eu-01'`;

const meta = {
  title: 'Modules/Nodes/ReverseTunnelJoinSection',
  component: ReverseTunnelJoinSection,
  args: {
    tunnelEnabled: true,
    loadingStatus: false,
    nodeName: 'edge-eu-01',
    onNodeNameChange: () => {},
    ttlMinutes: '15',
    onTtlMinutesChange: () => {},
    generated: null,
    remainingSec: 0,
    isExpired: false,
    copied: false,
    error: null,
    isGenerating: false,
    isRevoking: false,
    onGenerate: () => {},
    onRevoke: () => {},
    onCopy: () => {},
  },
} satisfies Meta<typeof ReverseTunnelJoinSection>;

export default meta;
type Story = StoryObj<typeof meta>;

export const ReadyToGenerate: Story = {};

export const GeneratedCommandActive: Story = {
  args: {
    generated: {
      id: 1,
      token: 'wgj_example_token_placeholder',
      node_name: 'edge-eu-01',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: SAMPLE_CA,
      join_command: SAMPLE_CMD,
      manual_join_command: SAMPLE_MANUAL_CMD,
      tunnel_enabled: true,
      expires_at: '2026-12-05T13:00:00Z',
      created_at: '2026-12-05T12:45:00Z',
    },
    remainingSec: 874,
    isExpired: false,
  },
};

export const GeneratedWithAppliedPresets: Story = {
  args: {
    ...GeneratedCommandActive.args,
    appliedPresetTags: [
      'Label: FI Edge',
      'Domain: edge-fi-05.example.com',
      'VM: hetzner-de (edge-fi-05-vm)',
      'DNS: edge-fi-05.example.com',
    ],
  },
};

export const GeneratedCommandCopied: Story = {
  args: {
    ...GeneratedCommandActive.args,
    copied: true,
  },
};

export const TunnelListenerDisabled: Story = {
  args: {
    tunnelEnabled: false,
  },
};

export const GenerationError: Story = {
  args: {
    error: 'internal mTLS CA is not initialized',
  },
};
