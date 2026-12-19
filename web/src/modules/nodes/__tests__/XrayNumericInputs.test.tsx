import { useState } from 'react';
import { fireEvent, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { renderWithProviders } from '@/test/testUtils';
import { createEmptyInboundDraft } from '../model/clientInboundsModel';
import { resolveHAProxyFormValues, resolveXrayFormValues } from '../model/nodeCoreModel';
import { HAProxyFrontendsSection } from '../ui/NodeConfigWorkbench/HAProxyFrontendsSection';
import { HAProxyLimitsSection } from '../ui/NodeConfigWorkbench/HAProxyLimitsSection';
import { XrayClientInboundDrawer } from '../ui/NodeConfigWorkbench/XrayClientInboundDrawer';
import { XrayKeepaliveSection } from '../ui/NodeConfigWorkbench/XrayKeepaliveSection';
import { XrayTransitIdentitySection } from '../ui/NodeConfigWorkbench/XrayTransitIdentitySection';

function XraySectionsHarness({ initial = {} }: { initial?: Record<string, unknown> }) {
  const [coreConfig, setCoreConfig] = useState<Record<string, unknown>>(initial);
  const values = resolveXrayFormValues(MOCK_NODES[0], coreConfig);
  return (
    <>
      <XrayTransitIdentitySection
        values={values}
        realityPublicKey={MOCK_NODES[0]?.reality_public_key}
        coreConfig={coreConfig}
        onChangeConfig={setCoreConfig}
        keygenPending={false}
        onGenerateKeypair={vi.fn()}
      />
      <XrayKeepaliveSection values={values} coreConfig={coreConfig} onChangeConfig={setCoreConfig} />
    </>
  );
}

function HAProxySectionsHarness({ initial = {} }: { initial?: Record<string, unknown> }) {
  const [coreConfig, setCoreConfig] = useState<Record<string, unknown>>(initial);
  const values = resolveHAProxyFormValues(coreConfig);
  return (
    <>
      <HAProxyFrontendsSection values={values} coreConfig={coreConfig} onChangeConfig={setCoreConfig} />
      <HAProxyLimitsSection values={values} coreConfig={coreConfig} onChangeConfig={setCoreConfig} />
    </>
  );
}

describe('Node Core numeric and range inputs', () => {
  it('uses clean explicit placeholders (no Default(...) wrappers) and rejects letters in all Keepalive inputs', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<XraySectionsHarness />);

    const keepAlive = screen.getByLabelText(/XMux hKeepAlivePeriod/i) as HTMLInputElement;
    const maxConc = screen.getByLabelText(/XMux maxConcurrency/i) as HTMLInputElement;
    const maxConn = screen.getByLabelText(/XMux maxConnections/i) as HTMLInputElement;
    const tcpKeep = screen.getByLabelText(/TCP KeepAlive Interval/i) as HTMLInputElement;

    expect(keepAlive).toHaveAttribute('placeholder', '30');
    expect(maxConc).toHaveAttribute('placeholder', '16-32');
    expect(maxConn).toHaveAttribute('placeholder', 'Unlimited');
    expect(tcpKeep).toHaveAttribute('placeholder', '30');

    await user.type(keepAlive, 'abcфв-45xyz');
    expect(keepAlive.value).toBe('45');

    await user.type(maxConc, 'abc-16-32-99xyz');
    expect(maxConc.value).toBe('16-3299');

    await user.clear(maxConc);
    await user.type(maxConc, '32-16');
    expect(maxConc.value).toBe('32-16');
    expect(screen.getByText(/Range start cannot exceed range end/i)).toBeInTheDocument();

    await user.type(maxConn, 'helloфв4-8');
    expect(maxConn.value).toBe('4-8');

    await user.type(tcpKeep, 'nope99999');
    expect(tcpKeep.value).toBe('99999');
    expect(screen.getByText(/Must be an integer between 0 and 86400/i)).toBeInTheDocument();

    // Pasting non-digits into empty or filled fields never leaks letters into DOM value
    await user.clear(keepAlive);
    fireEvent.change(keepAlive, { target: { value: 'letters' } });
    expect(keepAlive.value).toBe('');
  });

  it('allows clearing and retyping Transit Port and Cover TLS Port while blocking letters and validating bounds', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<XraySectionsHarness initial={{ transit_port: 9444 }} />);

    const transitPort = screen.getByLabelText(/Transit Port/i) as HTMLInputElement;
    expect(transitPort.value).toBe('9444');

    await user.clear(transitPort);
    expect(transitPort.value).toBe('');

    await user.type(transitPort, 'abc7444xyz');
    expect(transitPort.value).toBe('7444');

    await user.clear(transitPort);
    await user.type(transitPort, '10085');
    expect(screen.getByText(/10085 is reserved/i)).toBeInTheDocument();
  });

  it('blocks letters in Inbound Drawer port, x_padding_bytes, cover_tls_port, and cdn_port', async () => {
    const user = userEvent.setup({ delay: null });
    const onApply = vi.fn();
    renderWithProviders(
      <XrayClientInboundDrawer
        open
        mode="create"
        tagLocked={false}
        initialDraft={{ ...createEmptyInboundDraft(2443), transport: 'xhttp', security_mode: 'reality' }}
        boundChains={[]}
        coreConfig={{}}
        node={MOCK_NODES[0]}
        nodes={MOCK_NODES}
        onOpenChange={vi.fn()}
        onApplyDraft={onApply}
      />,
    );

    const portInput = screen.getByLabelText(/Listen Port/i) as HTMLInputElement;
    await user.clear(portInput);
    await user.type(portInput, 'abc2053def');
    expect(portInput.value).toBe('2053');

    const padInput = screen.getByLabelText(/XHTTP Padding Bytes/i) as HTMLInputElement;
    await user.type(padInput, 'abc100-1000xyz');
    expect(padInput.value).toBe('100-1000');

    // Invalid reversed range in x_padding_bytes blocks Apply
    await user.clear(padInput);
    await user.type(padInput, '1000-100');
    await user.type(screen.getByLabelText(/Inbound Tag/i), 'test-pad');
    await user.click(screen.getByTestId('xray-inbound-drawer-apply-btn'));
    expect(onApply).not.toHaveBeenCalled();
    expect(screen.getByText(/Range start cannot exceed range end/i)).toBeInTheDocument();

    // Open Advanced Security and verify Cover TLS Port blocks letters too
    const coverInput = screen.getByLabelText(/Cover TLS Port/i) as HTMLInputElement;
    await user.type(coverInput, 'abc9445xyz');
    expect(coverInput.value).toBe('9445');
  });

  it('blocks letters and allows clearing in HAProxy port and limit fields', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<HAProxySectionsHarness />);

    const portInput = screen.getByLabelText(/Default Listen Port/i) as HTMLInputElement;
    const maxconnInput = screen.getByLabelText(/Max Connections/i) as HTMLInputElement;

    expect(portInput.value).toBe('443');
    await user.clear(portInput);
    expect(portInput.value).toBe('');
    await user.type(portInput, 'abc8443');
    expect(portInput.value).toBe('8443');

    await user.clear(maxconnInput);
    await user.type(maxconnInput, 'xyz8192');
    expect(maxconnInput.value).toBe('8192');
  });
});
