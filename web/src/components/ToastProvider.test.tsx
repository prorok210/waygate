import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { I18nProvider } from "../i18n";
import { ToastProvider, ToastViewport } from "./ToastProvider";
import { useToast } from "./toastContext";
import {
  DEFAULT_TOAST_DURATIONS,
  enqueueToast,
  markToastClosing,
  MAX_VISIBLE_TOASTS,
  removeToast,
  type ToastItem
} from "./toastHelpers";

function NoProviderToastProbe() {
  const toast = useToast();
  return <span data-noop-id={toast.info("standalone")} />;
}

function DuplicateShowProbe() {
  const toast = useToast();
  const firstId = toast.success("Saved item");
  const secondId = toast.success("Saved item");
  const otherId = toast.info("Other item");
  return <span data-first-id={firstId} data-second-id={secondId} data-other-id={otherId} />;
}

describe("Toast system (helpers, SSR safety, variants, and accessibility)", () => {
  it("deduplicates matching toasts, enforces stack cap, and protects errors from eviction", () => {
    expect(DEFAULT_TOAST_DURATIONS).toEqual({
      success: 4000,
      info: 4500,
      warning: 6000,
      error: null
    });

    let queue: ToastItem[] = [];
    const r1 = enqueueToast(queue, { variant: "success", message: "Saved." }, 1000, "t-1");
    queue = r1.nextQueue;
    expect(queue).toHaveLength(1);
    expect(queue[0].durationMs).toBe(4000);

    // Duplicate message + variant updates in place and refreshes timestamp.
    const rDup = enqueueToast(
      queue,
      { variant: "success", message: "  Saved.  " },
      2500,
      "t-2"
    );
    queue = rDup.nextQueue;
    expect(rDup.id).toBe("t-1");
    expect(queue).toHaveLength(1);
    expect(queue[0].count).toBe(2);
    expect(queue[0].createdAt).toBe(2500);

    // Deduplicates by explicit stable id even if message text updates.
    const err1 = enqueueToast(
      queue,
      { id: "nodes-load", variant: "error", message: "First failure" },
      3000,
      "t-3"
    );
    queue = err1.nextQueue;
    const err2 = enqueueToast(
      queue,
      { id: "nodes-load", variant: "error", message: "Updated failure" },
      3500,
      "t-4"
    );
    queue = err2.nextQueue;
    expect(queue).toHaveLength(2);
    expect(queue[1].message).toBe("Updated failure");
    expect(queue[1].durationMs).toBeNull();

    // Fill past MAX_VISIBLE_TOASTS: oldest non-error is evicted while error toast stays.
    queue = enqueueToast(queue, { variant: "info", message: "Info 1" }, 4000, "t-5").nextQueue;
    queue = enqueueToast(
      queue,
      { variant: "warning", message: "Warn 1" },
      4100,
      "t-6"
    ).nextQueue;
    queue = enqueueToast(
      queue,
      { variant: "success", message: "Ok 2" },
      4200,
      "t-7"
    ).nextQueue;

    expect(queue).toHaveLength(MAX_VISIBLE_TOASTS);
    expect(queue.some((t) => t.id === "nodes-load")).toBe(true);
    expect(queue.some((t) => t.id === "t-1")).toBe(false);

    const closing = markToastClosing(queue, "nodes-load");
    expect(closing.find((t) => t.id === "nodes-load")?.closing).toBe(true);
    const revived = enqueueToast(
      closing,
      { variant: "error", message: "Updated failure" },
      4300,
      "t-8"
    );
    expect(revived.id).toBe("nodes-load");
    expect(revived.nextQueue.find((t) => t.id === "nodes-load")?.closing).toBe(false);
    expect(revived.nextQueue.find((t) => t.id === "nodes-load")?.count).toBe(3);
    expect(removeToast(closing, "nodes-load").some((t) => t.id === "nodes-load")).toBe(false);
  });

  it("returns the existing deduplicated toast ID synchronously on duplicate show() without options.id", () => {
    const html = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <DuplicateShowProbe />
        </ToastProvider>
      </I18nProvider>
    );
    expect(html).toContain('data-first-id="toast-1"');
    expect(html).toContain('data-second-id="toast-1"');
    expect(html).toContain('data-other-id="toast-3"');
  });

  it("renders all 4 toast variants with proper ARIA roles, progress bars, and error copy button in EN and RU", () => {
    const sampleToasts: ToastItem[] = [
      {
        id: "1",
        variant: "success",
        message: "Node synced",
        durationMs: 4000,
        createdAt: 100,
        count: 1
      },
      {
        id: "2",
        variant: "info",
        message: "Auto-detect active",
        durationMs: 4500,
        createdAt: 200,
        count: 1
      },
      {
        id: "3",
        variant: "warning",
        message: "Probe returned warning",
        durationMs: 6000,
        createdAt: 300,
        count: 1
      },
      {
        id: "4",
        variant: "error",
        message: "502 bad gateway",
        durationMs: null,
        createdAt: 400,
        count: 1
      }
    ];

    const enHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastViewport toasts={sampleToasts} onRequestClose={() => undefined} />
      </I18nProvider>
    );
    expect(enHtml).toContain('class="wg-toast-viewport"');
    expect(enHtml).toContain('role="region" aria-label="Notifications"');
    expect(enHtml).toContain(
      'class="wg-toast wg-toast-success" role="status" aria-live="polite"'
    );
    expect(enHtml).toContain(
      'class="wg-toast wg-toast-info" role="status" aria-live="polite"'
    );
    expect(enHtml).toContain(
      'class="wg-toast wg-toast-warning" role="status" aria-live="polite"'
    );
    expect(enHtml).toContain(
      'class="wg-toast wg-toast-error" role="alert" aria-live="assertive"'
    );
    expect(enHtml).toContain("Copy error");
    expect(enHtml).toContain('aria-label="Close notification"');
    expect(enHtml.match(/class="wg-toast-progress"/g)).toHaveLength(3);
    expect(enHtml.match(/Copy error/g)).toHaveLength(1);

    const ruHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ToastViewport toasts={sampleToasts} onRequestClose={() => undefined} />
      </I18nProvider>
    );
    expect(ruHtml).toContain('aria-label="Уведомления"');
    expect(ruHtml).toContain("Копировать ошибку");
    expect(ruHtml).toContain('aria-label="Закрыть уведомление"');

    // SSR renders cleanly both with ToastProvider and standalone without ToastProvider.
    const providerHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ToastProvider>
          <NoProviderToastProbe />
        </ToastProvider>
      </I18nProvider>
    );
    expect(providerHtml).toContain('data-noop-id="toast-1"');

    const standaloneHtml = renderToStaticMarkup(<NoProviderToastProbe />);
    expect(standaloneHtml).toContain('data-noop-id="noop"');
  });
});
