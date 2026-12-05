import type { Meta, StoryObj } from '@storybook/react-vite';
import { ReverseTunnelJoinSection } from './ReverseTunnelJoinSection';

const SAMPLE_CA = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
const SAMPLE_CMD = `waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_example_token_placeholder --ca-sha256 ${SAMPLE_CA} --name edge-eu-01`;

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
    outputFormat: 'cli',
    onOutputFormatChange: () => {},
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
      tunnel_enabled: true,
      expires_at: '2026-12-05T13:00:00Z',
      created_at: '2026-12-05T12:45:00Z',
    },
    remainingSec: 874,
    isExpired: false,
  },
};

export const GeneratedCommandCopied: Story = {
  args: {
    ...GeneratedCommandActive.args,
    copied: true,
  },
};

export const GeneratedCloudInitActive: Story = {
  args: {
    ...GeneratedCommandActive.args,
    outputFormat: 'cloud-init',
  },
};

export const GeneratedCloudInitNoNodeName: Story = {
  args: {
    ...GeneratedCommandActive.args,
    nodeName: '',
    outputFormat: 'cloud-init',
    generated: {
      id: 2,
      token: 'wgj_example_token_placeholder',
      node_name: '',
      server_url: 'wss://tunnel.example.com/agent/tunnel',
      ca_sha256: SAMPLE_CA,
      join_command: `waygate-agent join --server wss://tunnel.example.com/agent/tunnel --token wgj_example_token_placeholder --ca-sha256 ${SAMPLE_CA}`,
      tunnel_enabled: true,
      expires_at: '2026-12-05T13:00:00Z',
      created_at: '2026-12-05T12:45:00Z',
    },
  },
};

export const GeneratedCloudInitCopied: Story = {
  args: {
    ...GeneratedCloudInitActive.args,
    copied: true,
  },
};

export const GeneratedCloudInitRussian: Story = {
  args: {
    ...GeneratedCloudInitActive.args,
  },
  globals: {
    locale: 'ru',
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
