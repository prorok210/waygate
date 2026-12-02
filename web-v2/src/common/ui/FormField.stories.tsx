import preview from '../../../.storybook/preview';
import { FormField, TextInput, Textarea } from './index';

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
