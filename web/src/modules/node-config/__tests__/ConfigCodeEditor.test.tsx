import { useState } from 'react';
import { describe, expect, it } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { ConfigCodeEditor } from '@/modules/node-config';

function ControlledEditor({ initial, configFormat = 'json' }: { initial: string; configFormat?: string }) {
  const [value, setValue] = useState(initial);
  return (
    <ConfigCodeEditor
      id="test-code-editor"
      ariaLabel="Raw config"
      configFormat={configFormat}
      value={value}
      onChange={setValue}
    />
  );
}

describe('ConfigCodeEditor', () => {
  it('renders live syntax highlight overlay for JSON and HAProxy formats without italic styling', () => {
    const { rerender } = render(
      <ControlledEditor initial={'{\n  "port": 8443,\n  "enabled": true\n}'} configFormat="json" />,
    );

    const highlight = screen.getByTestId('config-code-highlight');
    expect(highlight).toHaveTextContent('"port"');
    expect(highlight).toHaveTextContent('8443');
    expect(highlight.querySelector('.text-syntax-key')).not.toBeNull();
    expect(highlight.querySelector('.text-syntax-number')).not.toBeNull();
    expect(highlight.querySelector('.text-accent-signal')).not.toBeNull();
    expect(highlight.querySelector('.italic')).toBeNull();

    rerender(
      <ControlledEditor
        key="haproxy"
        initial={'# comment\nfrontend sni_in\n  bind *:443\n'}
        configFormat="haproxy"
      />,
    );
    const haHighlight = screen.getByTestId('config-code-highlight');
    expect(haHighlight).toHaveTextContent('frontend sni_in');
    expect(haHighlight.querySelector('.italic')).toBeNull();
  });

  it('inserts 2-space indent on Tab, indents/outdents multi-line selection, auto-indents braces on Enter, and blurs on Escape', () => {
    render(<ControlledEditor initial={'{"a":1}'} />);
    const textarea = screen.getByLabelText('Raw config') as HTMLTextAreaElement;
    textarea.focus();

    // Enter between { and } expands into indented block
    textarea.setSelectionRange(1, 6);
    fireEvent.change(textarea, { target: { value: '{}' } });
    textarea.setSelectionRange(1, 1);
    fireEvent.keyDown(textarea, { key: 'Enter' });
    expect(textarea.value).toBe('{\n  \n}');

    // Tab at caret inserts 2 spaces
    fireEvent.change(textarea, { target: { value: 'line1\nline2' } });
    textarea.setSelectionRange(0, 0);
    fireEvent.keyDown(textarea, { key: 'Tab' });
    expect(textarea.value).toBe('  line1\nline2');

    // Multi-line Tab indents both lines
    textarea.setSelectionRange(0, textarea.value.length);
    fireEvent.keyDown(textarea, { key: 'Tab' });
    expect(textarea.value).toBe('    line1\n  line2');

    // Multi-line Shift+Tab outdents both lines
    textarea.setSelectionRange(0, textarea.value.length);
    fireEvent.keyDown(textarea, { key: 'Tab', shiftKey: true });
    expect(textarea.value).toBe('  line1\nline2');

    // Escape blurs editor
    expect(document.activeElement).toBe(textarea);
    fireEvent.keyDown(textarea, { key: 'Escape' });
    expect(document.activeElement).not.toBe(textarea);
  });
});
