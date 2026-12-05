import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { HopCapsule } from './HopCapsule';

const meta = preview.meta({
  title: 'Chains/HopCapsule',
  component: HopCapsule,
  args: {
    hopIndex: 0,
    kind: 'node',
    role: 'client_termination',
    name: 'core-de-02',
    coreOrProtocol: 'xray',
    port: 443,
    isDefaultPort: false,
    address: '192.0.2.10',
  },
});

export const XrayDefaultPort = meta.story({
  args: {
    hopIndex: 0,
    kind: 'node',
    role: 'client_termination',
    name: 'exit-us-03',
    coreOrProtocol: 'xray',
    port: 0,
    isDefaultPort: true,
    address: '203.0.113.77',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':443 (default)');
    await expect(canvasElement.textContent).not.toMatch(/:auto/i);
  },
});

export const HaproxyCustomDefaultPort = meta.story({
  args: {
    hopIndex: 0,
    kind: 'node',
    role: 'entry_relay',
    name: 'edge-eu-ha',
    coreOrProtocol: 'haproxy',
    port: 8443,
    isDefaultPort: true,
    address: '198.51.100.42',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':8443 (default)');
  },
});

export const ExplicitCustomPort = meta.story({
  args: {
    port: 9443,
    isDefaultPort: false,
  },
});

export const AllRolesAndEdgeCases = meta.story({
  render: () => (
    <div className="grid max-w-3xl grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={0}
          kind="node"
          role="entry_relay"
          name="edge-eu-01"
          coreOrProtocol="haproxy"
          port={8443}
          isDefaultPort
          address="198.51.100.42"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={1}
          kind="node"
          role="client_termination"
          name="core-de-02-very-long-hostname-truncates"
          coreOrProtocol="xray"
          port={8444}
          address="192.0.2.10"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={2}
          kind="gateway"
          role="egress"
          name="gw-egress-01"
          coreOrProtocol="vless"
          port={443}
          address="203.0.113.55"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={2}
          kind="node"
          role="egress"
          name="drop-blackhole-exit"
          coreOrProtocol="xray"
          port={null}
          isBlackhole
          address="blackhole"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={1}
          kind="node"
          role="client_termination"
          name="target"
          coreOrProtocol="xray"
          port={443}
          address="192.0.2.10"
          isDropTarget
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={0}
          kind="node"
          role="client_termination"
          name="dragging-node"
          coreOrProtocol="xray"
          port={9443}
          address="192.0.2.10"
          isDragging
        />
      </div>
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  args: {
    hopIndex: 0,
    kind: 'node',
    role: 'client_termination',
    name: 'exit-us-03',
    coreOrProtocol: 'xray',
    port: 443,
    isDefaultPort: true,
    address: '203.0.113.77',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':443 (по умолч.)');
    await expect(canvasElement.textContent).not.toMatch(/:auto/i);
  },
});
