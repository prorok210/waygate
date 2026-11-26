import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WaygateApiClient } from "./api/client";
import { App } from "./App";

const noopApi = new WaygateApiClient({
  fetchImpl: () => Promise.resolve(new Response("{}", { status: 200 }))
});

describe("App shell", () => {
  it("renders the control plane heading and core boundaries", () => {
    const html = renderToStaticMarkup(<App />);
    expect(html).toContain("waygate");
    expect(html).toContain("go:embed");
    expect(html).toContain("Mutual mTLS");
  });

  it("renders authenticated workspace shell with all 5 navigation tabs and theme toggle", () => {
    const darkHtml = renderToStaticMarkup(
      <App
        api={noopApi}
        initialAdmin={{ id: 1, username: "admin", totp_enabled: true }}
        initialTab="dashboard"
        initialTheme="dark"
      />
    );
    expect(darkHtml).toContain("Мониторинг");
    expect(darkHtml).toContain("Пользователи");
    expect(darkHtml).toContain("Выходы / Upstreams");
    expect(darkHtml).toContain("Узлы и аудит");
    expect(darkHtml).toContain("IP и провайдеры");
    expect(darkHtml).toContain("Безопасность / 2FA");
    expect(darkHtml).toContain("Светлая");
    expect(darkHtml).toContain("2FA");

    const lightIpHtml = renderToStaticMarkup(
      <App
        api={noopApi}
        initialAdmin={{ id: 1, username: "admin", totp_enabled: false }}
        initialTab="ip"
        initialTheme="light"
      />
    );
    expect(lightIpHtml).toContain("IP-адреса и провайдеры");
    expect(lightIpHtml).toContain("Тёмная");
    expect(lightIpHtml).toContain("без 2FA");
  });
});
