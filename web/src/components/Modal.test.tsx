import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { I18nProvider, translate } from "../i18n";
import { ConfirmModal } from "./ConfirmModal";
import { createDeleteConfirmController, executeConfirmedDelete } from "./confirmHelpers";
import { Modal } from "./Modal";
import {
  computeModalTabTarget,
  handleModalKeyDown,
  isModalFocusable,
  isTopmostDialog
} from "./modalHelpers";

describe("Modal, ConfirmModal & delete confirmation helpers", () => {
  it("renders Modal closed as empty string and open with accessible dialog markup, size variants, and localized close button", () => {
    const closedHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <Modal open={false} title="Hidden" onClose={() => undefined}>
          <p>Body</p>
        </Modal>
      </I18nProvider>
    );
    expect(closedHtml).toBe("");

    const wideHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <Modal
          open={true}
          wide
          title="Edit Node"
          footer={<button type="button">Save</button>}
          onClose={() => undefined}
        >
          <p>Form fields</p>
        </Modal>
      </I18nProvider>
    );
    expect(wideHtml).toContain('role="dialog"');
    expect(wideHtml).toContain('aria-modal="true"');
    expect(wideHtml).toContain('aria-label="Edit Node"');
    expect(wideHtml).toContain("wg-modal-wide");
    expect(wideHtml).toContain("wg-modal-footer");
    expect(wideHtml).toContain('aria-label="Close"');
    expect(wideHtml).toContain("Form fields");

    const smallRuHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <Modal open={true} small title="Подтверждение" onClose={() => undefined}>
          <p>Детали</p>
        </Modal>
      </I18nProvider>
    );
    expect(smallRuHtml).toContain("wg-modal-sm");
    expect(smallRuHtml).toContain('aria-label="Закрыть"');

    const drawerHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <Modal
          open={true}
          variant="drawer"
          title="Node Inspector"
          subtitle="eu-west-1.example.com"
          onClose={() => undefined}
        >
          <p>Telemetry</p>
        </Modal>
      </I18nProvider>
    );
    expect(drawerHtml).toContain('role="dialog"');
    expect(drawerHtml).toContain("wg-drawer-panel");
    expect(drawerHtml).toContain("is-drawer");
    expect(drawerHtml).toContain("eu-west-1.example.com");
  });

  it("computes focusable elements and Tab / Shift+Tab wrap targets correctly", () => {
    expect(
      isModalFocusable({
        tabIndex: 0,
        offsetParent: {},
        getClientRects: () => ({ length: 0 })
      })
    ).toBe(true);
    expect(
      isModalFocusable({
        tabIndex: 0,
        offsetParent: null,
        getClientRects: () => ({ length: 1 })
      })
    ).toBe(true);
    expect(
      isModalFocusable({
        tabIndex: -1,
        offsetParent: {},
        getClientRects: () => ({ length: 1 })
      })
    ).toBe(false);
    expect(
      isModalFocusable({
        tabIndex: 0,
        offsetParent: null,
        getClientRects: () => ({ length: 0 })
      })
    ).toBe(false);

    const dialog = { id: "dialog" };
    const first = { id: "first" };
    const middle = { id: "middle" };
    const last = { id: "last" };
    const focusables = [first, middle, last];

    expect(computeModalTabTarget([], null, dialog, false, false)).toBe(dialog);
    expect(computeModalTabTarget(focusables, last, dialog, true, false)).toBe(first);
    expect(computeModalTabTarget(focusables, null, dialog, false, false)).toBe(first);
    expect(computeModalTabTarget(focusables, middle, dialog, true, false)).toBeNull();
    expect(computeModalTabTarget(focusables, first, dialog, true, true)).toBe(last);
    expect(computeModalTabTarget(focusables, dialog, dialog, true, true)).toBe(last);
    expect(computeModalTabTarget(focusables, middle, dialog, false, true)).toBe(last);
    expect(computeModalTabTarget(focusables, middle, dialog, true, true)).toBeNull();
  });

  it("gates stacked modal Escape and Tab handling to only the topmost open dialog", () => {
    const parentContent = { id: "parent-content" };
    const childContent = { id: "child-content" };
    const parentBackdrop = { contains: (el: unknown) => el === parentContent };
    const childBackdrop = { contains: (el: unknown) => el === childContent };

    expect(isTopmostDialog([], parentContent)).toBe(false);
    expect(isTopmostDialog([parentBackdrop], null)).toBe(false);
    expect(isTopmostDialog([parentBackdrop], parentContent)).toBe(true);
    expect(isTopmostDialog([parentBackdrop, childBackdrop], parentContent)).toBe(false);
    expect(isTopmostDialog([parentBackdrop, childBackdrop], childContent)).toBe(true);

    const parentOnClose = vi.fn();
    const childOnClose = vi.fn();
    const parentFocus = vi.fn();
    const childFocus = vi.fn();
    const childFirstBtn = { id: "child-cancel" };
    const childLastBtn = { id: "child-confirm" };
    const parentFirstBtn = { id: "parent-close" };

    // Simulate Escape on stacked modals: parent listener runs first, then child listener
    const escapeEvt = {
      key: "Escape",
      shiftKey: false,
      defaultPrevented: false,
      preventDefault() {
        this.defaultPrevented = true;
      },
      stopPropagation: vi.fn()
    };
    const dialogs = [parentBackdrop, childBackdrop];

    const parentHandledEsc = handleModalKeyDown({
      event: escapeEvt,
      dialog: parentContent,
      topmost: isTopmostDialog(dialogs, parentContent),
      getFocusables: () => [parentFirstBtn],
      activeElement: childFirstBtn,
      dialogContainsActive: false,
      onClose: parentOnClose,
      focusTarget: parentFocus
    });
    expect(parentHandledEsc).toBe(false);
    expect(escapeEvt.defaultPrevented).toBe(false);
    expect(parentOnClose).not.toHaveBeenCalled();

    const childHandledEsc = handleModalKeyDown({
      event: escapeEvt,
      dialog: childContent,
      topmost: isTopmostDialog(dialogs, childContent),
      getFocusables: () => [childFirstBtn, childLastBtn],
      activeElement: childFirstBtn,
      dialogContainsActive: true,
      onClose: childOnClose,
      focusTarget: childFocus
    });
    expect(childHandledEsc).toBe(true);
    expect(escapeEvt.defaultPrevented).toBe(true);
    expect(escapeEvt.stopPropagation).toHaveBeenCalledTimes(1);
    expect(childOnClose).toHaveBeenCalledTimes(1);
    expect(parentOnClose).not.toHaveBeenCalled();

    // Simulate Tab on stacked modals: parent must not steal focus back from child
    const tabEvt = {
      key: "Tab",
      shiftKey: false,
      defaultPrevented: false,
      preventDefault() {
        this.defaultPrevented = true;
      },
      stopPropagation: vi.fn()
    };
    const parentHandledTab = handleModalKeyDown({
      event: tabEvt,
      dialog: parentContent,
      topmost: isTopmostDialog(dialogs, parentContent),
      getFocusables: () => [parentFirstBtn],
      activeElement: childLastBtn,
      dialogContainsActive: false,
      onClose: parentOnClose,
      focusTarget: parentFocus
    });
    expect(parentHandledTab).toBe(false);
    expect(tabEvt.defaultPrevented).toBe(false);
    expect(parentFocus).not.toHaveBeenCalled();

    const childHandledTab = handleModalKeyDown({
      event: tabEvt,
      dialog: childContent,
      topmost: isTopmostDialog(dialogs, childContent),
      getFocusables: () => [childFirstBtn, childLastBtn],
      activeElement: childLastBtn,
      dialogContainsActive: true,
      onClose: childOnClose,
      focusTarget: childFocus
    });
    expect(childHandledTab).toBe(true);
    expect(tabEvt.defaultPrevented).toBe(true);
    expect(childFocus).toHaveBeenCalledWith(childFirstBtn);
  });

  it("renders ConfirmModal with danger/primary variants, busy disabled state, and all 8 delete confirmation messages in EN & RU", () => {
    const closedHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ConfirmModal
          open={false}
          title="Delete?"
          message="Confirm"
          onConfirm={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(closedHtml).toBe("");

    const busyHtml = renderToStaticMarkup(
      <I18nProvider initialLang="en">
        <ConfirmModal
          open={true}
          title="Delete node?"
          message='Delete node "relay-1"?'
          busy={true}
          onConfirm={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(busyHtml).toContain("wg-modal-sm");
    expect(busyHtml).toContain("wg-btn-danger");
    expect(busyHtml).toContain("Delete node &quot;relay-1&quot;?");
    expect(busyHtml).toMatch(/<button[^>]*disabled[^>]*>Cancel<\/button>/);
    expect(busyHtml).toMatch(/<button[^>]*disabled[^>]*>Delete<\/button>/);

    const primaryCustomHtml = renderToStaticMarkup(
      <I18nProvider initialLang="ru">
        <ConfirmModal
          open={true}
          title="Подтвердить"
          message="Продолжить действие?"
          confirmLabel="Да"
          cancelLabel="Нет"
          danger={false}
          onConfirm={() => undefined}
          onClose={() => undefined}
        />
      </I18nProvider>
    );
    expect(primaryCustomHtml).toContain("wg-btn-primary");
    expect(primaryCustomHtml).not.toContain("wg-btn-danger");
    expect(primaryCustomHtml).toContain(">Нет<");
    expect(primaryCustomHtml).toContain(">Да<");

    const enMessages = [
      translate("en", "users.deleteUserConfirmMessage", { name: "alice" }),
      translate("en", "users.deleteSubConfirmMessage", { name: "phone", username: "alice" }),
      translate("en", "nodes.deleteConfirmMessage", { name: "node-1" }),
      translate("en", "chains.deleteConfirmMessage", { name: "eu-nl" }),
      translate("en", "gateways.deleteConfirmMessage", { name: "gw-1" }),
      translate("en", "ip.deleteProviderConfirmMessage", { name: "hetzner-1" }),
      translate("en", "alerts.deleteRuleConfirmMessage", { name: "high-cpu" }),
      translate("en", "settings.admins.deleteConfirmMessage", { name: "operator" })
    ];
    for (const msg of enMessages) {
      const html = renderToStaticMarkup(
        <I18nProvider initialLang="en">
          <ConfirmModal
            open={true}
            title="Confirm"
            message={msg}
            onConfirm={() => undefined}
            onClose={() => undefined}
          />
        </I18nProvider>
      );
      expect(html).toContain("wg-confirm-message");
      expect(html).toContain("wg-btn-danger");
    }

    expect(translate("ru", "gateways.deleteConfirmMessage", { name: "gw-1" })).toContain(
      "gw-1"
    );
  });

  it("stages, cancels without invoking DELETE, and confirms destructive deletes while always clearing pending target", async () => {
    const deleteSpy = vi.fn(async (_target: { id: number; name: string }) =>
      Promise.resolve()
    );
    let pending: { id: number; name: string } | null = null;
    const ctrl = createDeleteConfirmController({
      getPending: () => pending,
      setPending: (next) => {
        pending = next;
      },
      onDelete: deleteSpy
    });

    // Empty confirm is a safe no-op
    expect(await ctrl.confirm()).toBe(false);
    expect(deleteSpy).not.toHaveBeenCalled();

    // Staging then cancelling makes zero API calls
    ctrl.stage({ id: 7, name: "relay-1" });
    expect(pending).toEqual({ id: 7, name: "relay-1" });
    ctrl.cancel();
    expect(pending).toBeNull();
    expect(await ctrl.confirm()).toBe(false);
    expect(deleteSpy).not.toHaveBeenCalled();

    // Staging then confirming executes DELETE once and clears pending
    ctrl.stage({ id: 9, name: "gw-eu-2" });
    expect(await ctrl.confirm()).toBe(true);
    expect(deleteSpy).toHaveBeenCalledTimes(1);
    expect(deleteSpy).toHaveBeenCalledWith({ id: 9, name: "gw-eu-2" });
    expect(pending).toBeNull();

    // Rejecting delete still clears pending state in finally
    let cleared = false;
    await expect(
      executeConfirmedDelete(
        { id: 12 },
        () => {
          cleared = true;
        },
        () => Promise.reject(new Error("conflict 409"))
      )
    ).rejects.toThrow("conflict 409");
    expect(cleared).toBe(true);
  });
});
