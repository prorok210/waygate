import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { App } from "./App";

describe("App shell", () => {
  it("renders the control plane heading and core boundaries", () => {
    const html = renderToStaticMarkup(<App />);
    expect(html).toContain("waygate");
    expect(html).toContain("go:embed");
    expect(html).toContain("Mutual mTLS");
  });
});
