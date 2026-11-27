import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Select } from "./Select";

describe("Select component", () => {
  it("renders accessible combobox trigger, selected label, badge, and hidden listbox options", () => {
    const html = renderToStaticMarkup(
      <Select
        id="wg-demo-select"
        ariaLabel="Choose node"
        value="2"
        options={[
          { value: "1", label: "relay-1", badge: "relay" },
          { value: "2", label: "exit-1", badge: "exit", description: "Primary exit" }
        ]}
        onChange={() => undefined}
      />
    );

    expect(html).toContain('id="wg-demo-select"');
    expect(html).toContain('role="combobox"');
    expect(html).toContain('aria-haspopup="listbox"');
    expect(html).toContain('aria-expanded="false"');
    expect(html).toContain('aria-label="Choose node"');
    expect(html).toContain("exit-1");
    expect(html).toContain("wg-select-badge");
    expect(html).toContain('role="listbox"');
    expect(html).toContain('data-value="1"');
    expect(html).toContain('data-value="2"');
    expect(html).toContain('aria-selected="true"');
    expect(html).not.toContain("<select");
  });

  it("renders placeholder styling, disabled state, autoWidth class, and required proxy input", () => {
    const html = renderToStaticMarkup(
      <Select
        id="wg-req-select"
        value=""
        placeholder="Pick an item"
        required
        disabled
        autoWidth
        options={[
          { value: "", label: "Pick an item" },
          { value: "a", label: "Alpha" }
        ]}
        onChange={() => undefined}
      />
    );

    expect(html).toContain("is-placeholder");
    expect(html).toContain("is-auto");
    expect(html).toContain('aria-required="true"');
    expect(html).toContain("wg-select-required-proxy");
    expect(html).toContain("disabled");
  });

  it("handles empty options list gracefully using placeholder fallback", () => {
    const html = renderToStaticMarkup(
      <Select
        value=""
        placeholder="Nothing available"
        options={[]}
        onChange={() => undefined}
      />
    );
    expect(html).toContain("Nothing available");
    expect(html).toContain("is-placeholder");
  });
});
