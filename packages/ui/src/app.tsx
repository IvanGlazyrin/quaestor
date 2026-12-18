/**
 * Embedded app entry (built as standalone `quaestor-ui.js` for backends).
 * Boots an Inertia app reading `data-page`, resolving Quaestor pages, and
 * refuses to boot when the adapter speaks a different contract version.
 */
import { StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { createInertiaApp, type ResolvedComponent } from "@inertiajs/react";
import { CONTRACT_VERSION, type SharedProps } from "@quaestor/spec";
import { registerBuiltinWidgets } from "./widgets/register-builtins";
import { installQuaestorRuntime } from "./runtime";
import ResourceIndex from "./pages/ResourceIndex";
import ResourceForm from "./pages/ResourceForm";
import Builder from "./pages/Builder";
import "./styles/globals.css";

registerBuiltinWidgets();
installQuaestorRuntime();

/* ------------------------------------------------------------------ */
/* Contract gate (RISK_REGISTER R21)                                   */
/* ------------------------------------------------------------------ */

/** Outcome of comparing the adapter's shared props with this UI build. */
export type ContractCheck =
  | { ok: true; version: number }
  | { ok: false; reason: "missing" | "invalid" | "mismatch"; expected: number; actual: unknown };

/**
 * Compare the `contractVersion` Inertia shared prop sent by the backend
 * adapter with the version this UI bundle was built against.
 *
 * Missing, non-numeric and mismatched values all fail: an old adapter must
 * never be silently interpreted with a newer contract. The reason mirrors
 * what the error screen prints (`missing` / `invalid (...)` / the version).
 */
export function checkContractVersion(sharedProps: { contractVersion?: unknown } | null | undefined): ContractCheck {
  const actual = sharedProps?.contractVersion;
  if (actual == null) {
    return { ok: false, reason: "missing", expected: CONTRACT_VERSION, actual };
  }
  if (typeof actual !== "number") {
    return { ok: false, reason: "invalid", expected: CONTRACT_VERSION, actual };
  }
  if (actual !== CONTRACT_VERSION) {
    return { ok: false, reason: "mismatch", expected: CONTRACT_VERSION, actual };
  }
  return { ok: true, version: actual };
}

function describeReceived(check: Extract<ContractCheck, { ok: false }>): string {
  if (check.reason === "missing") return "missing";
  if (typeof check.actual !== "number") {
    const rendered = JSON.stringify(check.actual);
    return `invalid (${rendered ?? String(check.actual)})`;
  }
  return String(check.actual);
}

/**
 * Explicit developer-facing failure screen: never a blank page and never a
 * silent fallback when the adapter/UI contract does not match.
 */
export function ContractErrorScreen({ check }: { check: ContractCheck }) {
  if (check.ok) return null;
  return (
    <div
      role="alert"
      data-testid="contract-error"
      className="flex min-h-screen items-center justify-center bg-background p-6 text-foreground"
    >
      <div className="w-full max-w-2xl space-y-4 rounded-lg border border-destructive/40 bg-card p-6 shadow-sm">
        <h1 className="text-xl font-semibold text-destructive">Quaestor UI contract mismatch</h1>
        <p className="text-sm text-muted-foreground">
          The backend adapter and this UI bundle do not speak the same Inertia contract version. The admin panel is not
          rendered to avoid silently misinterpreting props.
        </p>
        <div className="space-y-1 font-mono text-sm">
          <p>Expected (UI) contract version: {check.expected}</p>
          <p>Received (adapter) contract version: {describeReceived(check)}</p>
        </div>
        <p className="text-sm text-muted-foreground">
          Rebuild the embedded UI bundle and/or update the backend adapter so both ship CONTRACT_VERSION{" "}
          {check.expected}.
        </p>
      </div>
    </div>
  );
}

/** Renders the admin app only when the adapter speaks this UI's contract. */
export function ContractGate({
  sharedProps,
  children,
}: {
  sharedProps?: Partial<SharedProps> | null;
  children: ReactNode;
}) {
  const check = checkContractVersion(sharedProps);
  if (!check.ok) return <ContractErrorScreen check={check} />;
  return <>{children}</>;
}

// Inertia page components keyed by component name returned by the backend.
// ResolvedComponent is Inertia's own contract for a page component.
const pages: Record<string, ResolvedComponent> = {
  ResourceIndex,
  ResourceForm,
  Builder,
};

createInertiaApp({
  id: "app",
  resolve: (name: string) => {
    const page = pages[name];
    if (!page) {
      console.error(`[quaestor] unknown Inertia page: ${name}`);
      return pages.ResourceIndex;
    }
    return page;
  },
  setup({ el, App, props }) {
    const sharedProps = props.initialPage?.props as Partial<SharedProps> | undefined;
    createRoot(el).render(
      <StrictMode>
        <ContractGate sharedProps={sharedProps}>
          <App {...props} />
        </ContractGate>
      </StrictMode>,
    );
  },
  progress: { color: "#4f46e5" },
});
