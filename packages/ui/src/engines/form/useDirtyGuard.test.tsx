/** Guard primitive used by the form: bypass is one-shot, then the guard re-arms. */
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { I18nProvider, translate } from "@/lib/i18n";
import { useDirtyGuard } from "./useDirtyGuard";

const UNSAVED = translate("form.unsavedChanges");

function fireInertiaBefore(): CustomEvent {
  const event = new CustomEvent("inertia:before", { cancelable: true, detail: { visit: {} } });
  document.dispatchEvent(event);
  return event;
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("useDirtyGuard", () => {
  it("does not register a guard while the form is clean", () => {
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    renderHook(() => useDirtyGuard(false));

    expect(fireInertiaBefore().defaultPrevented).toBe(false);
    expect(confirmSpy).not.toHaveBeenCalled();
  });

  it("bypasses exactly the next navigation (the form's own submit), then re-arms", () => {
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { result } = renderHook(() => useDirtyGuard(true));

    act(() => result.current.bypassNext());
    expect(fireInertiaBefore().defaultPrevented).toBe(false);
    expect(confirmSpy).not.toHaveBeenCalled();

    const next = fireInertiaBefore();
    expect(confirmSpy).toHaveBeenCalledWith(UNSAVED);
    expect(next.defaultPrevented).toBe(true);
  });

  it("asks in English under the en locale", () => {
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <I18nProvider locale="en">{children}</I18nProvider>
    );
    renderHook(() => useDirtyGuard(true), { wrapper });

    fireInertiaBefore();
    const message = confirmSpy.mock.calls[0]![0] as string;
    expect(message).toBe(translate("form.unsavedChanges", undefined, undefined, "en"));
    expect(message).not.toMatch(/[А-Яа-яЁё]/);
  });

  it("does not carry a bypass taken on a clean form into the next dirty period", () => {
    // Submit of a clean form calls bypassNext, but no `before` listener exists
    // while clean to consume it. After a 422 the user edits a field: the stale
    // bypass must not silently let the next navigation (cancel) through.
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { result, rerender } = renderHook(({ dirty }) => useDirtyGuard(dirty), {
      initialProps: { dirty: false },
    });

    act(() => result.current.bypassNext());
    rerender({ dirty: true });

    const event = fireInertiaBefore();
    expect(confirmSpy).toHaveBeenCalledWith(UNSAVED);
    expect(event.defaultPrevented).toBe(true);
  });
});
