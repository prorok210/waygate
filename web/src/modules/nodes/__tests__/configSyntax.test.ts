import { describe, expect, it } from 'vitest';
import { computeLineDiff, formatConfigForDisplay } from '../model/configSyntax';

describe('formatConfigForDisplay', () => {
  it('pretty-prints compact single-line JSON when format is json', () => {
    const compact = '{"api":{"tag":"api"},"inbounds":[{"port":8443,"protocol":"vless"}]}';
    const pretty = formatConfigForDisplay(compact, 'json');

    expect(pretty).toBe(
      '{\n  "api": {\n    "tag": "api"\n  },\n  "inbounds": [\n    {\n      "port": 8443,\n      "protocol": "vless"\n    }\n  ]\n}',
    );
    expect(computeLineDiff(pretty, pretty).every((line) => line.type === 'same')).toBe(true);
  });

  it('returns invalid JSON, empty text, and haproxy configs unchanged', () => {
    const template = '{"inbounds":[{"port":{{ .ListenPort }}}]}';
    expect(formatConfigForDisplay(template, 'json')).toBe(template);
    expect(formatConfigForDisplay('', 'json')).toBe('');

    const haproxy = 'frontend tls_in\n  bind :443\n';
    expect(formatConfigForDisplay(haproxy, 'haproxy')).toBe(haproxy);
  });
});
