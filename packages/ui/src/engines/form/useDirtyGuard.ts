/**
 * Guards unsaved form changes (F01).
 *
 * - `beforeunload` covers closing/reloading the page (the browser owns that dialog);
 * - Inertia's cancelable `before` event covers every client-side navigation
 *   (breadcrumbs, cancel button, links). `window.confirm` is used because the
 *   `before` listener must decide synchronously whether to allow the visit.
 *
 * `bypassNext` lets the form's own submit through without a prompt.
 */
import { useEffect, useMemo, useRef } from "react";
import { router } from "@inertiajs/react";
import { useT } from "@/lib/i18n";

export interface DirtyGuard {
  /** Skip the prompt for the next navigation (the form's own submit). */
  bypassNext: () => void;
}

export function useDirtyGuard(dirty: boolean): DirtyGuard {
  const bypass = useRef(false);
  const t = useT();

  useEffect(() => {
    if (!dirty) {
      bypass.current = false;
      return;
    }
    // Entering a dirty period: a bypass taken while the form was clean (the
    // submit of an unchanged form) was never consumed - no `before` listener
    // existed then. Carrying it over would let the next navigation (cancel
    // after a 422) slip through without confirmation and lose the edits.
    bypass.current = false;

    const handleBeforeUnload = (event: BeforeUnloadEvent) => {
      if (bypass.current) return;
      event.preventDefault();
      // Legacy browsers only show the native prompt when returnValue is set.
      event.returnValue = "";
    };

    const offBefore = router.on("before", (event) => {
      if (bypass.current) {
        bypass.current = false;
        return;
      }
      if (window.confirm(t("form.unsavedChanges"))) return;
      event.preventDefault();
      return false;
    });

    window.addEventListener("beforeunload", handleBeforeUnload);
    return () => {
      window.removeEventListener("beforeunload", handleBeforeUnload);
      offBefore();
    };
  }, [dirty, t]);

  return useMemo(
    () => ({
      bypassNext: () => {
        bypass.current = true;
      },
    }),
    [],
  );
}
