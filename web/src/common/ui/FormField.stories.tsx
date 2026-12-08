import { useState } from 'react';
import { expect, userEvent } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { FormField, SecretInput, TextInput, Textarea } from './index';

const meta = preview.meta({
  title: 'UI/FormField',
  component: FormField,
  args: {
    id: 'story-agent-addr',
    label: 'Agent Overlay Address',
    required: true,
    helperText: 'Loopback or RFC 1918 / ULA host:port on wg0.',
    children: null,
  },
});

export const States = meta.story({
  render: () => (
    <div className="flex max-w-md flex-col gap-4">
      <FormField
        id="ff-agent"
        label="Agent Overlay Address"
        required
        helperText="Loopback or RFC 1918 / ULA host:port on wg0."
      >
        <TextInput id="ff-agent" monospace defaultValue="10.250.0.2:9223" />
      </FormField>
      <FormField id="ff-sni" label="Public Domain" error="Must be a valid hostname (e.g. edge.example.com).">
        <TextInput id="ff-sni" hasError defaultValue="invalid host" />
      </FormField>
      <FormField id="ff-note" label="Operator Note" optional>
        <Textarea id="ff-note" rows={2} placeholder="Maintenance window or provider notes" />
      </FormField>
    </div>
  ),
});

function SecretInputDemo() {
  const [secret, setSecret] = useState('example-password-token');
  return (
    <div className="flex max-w-md flex-col gap-4">
      <FormField id="ff-secret" label="Password" required helperText="Stored encrypted at rest.">
        <SecretInput id="ff-secret" value={secret} onChange={(e) => setSecret(e.target.value)} copyable />
      </FormField>
    </div>
  );
}

export const SecretInputFocused = meta.story({
  render: () => <SecretInputDemo />,
  play: async ({ canvas }) => {
    const input = canvas.getByLabelText(/Password/);
    await userEvent.click(input);
    const inputStyle = getComputedStyle(input);
    await expect(inputStyle.outlineStyle).toBe('none');
    await expect(inputStyle.boxShadow).toBe('none');

    const wrapper = input.closest('.waygate-composite-input');
    await expect(wrapper).not.toBeNull();
    const wrapperStyle = getComputedStyle(wrapper!);
    await expect(wrapperStyle.borderRadius).toBe('8px');
    await expect(wrapperStyle.outlineStyle).toBe('solid');
    await expect(wrapperStyle.boxShadow).not.toBe('none');
  },
});
