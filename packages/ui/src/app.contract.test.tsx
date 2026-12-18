/**
 * Inertia contract gate: the embedded app must never boot silently against an
 * adapter that speaks a different contract version (RISK_REGISTER R21).
 */
import { afterEach, describe, it, expect, vi } from "vitest";
import { act, type ComponentType } from "react";
import { render, screen, within } from "@testing-library/react";
import { CONTRACT_VERSION } from "@quaestor/spec";

interface MountArgs {
  el: HTMLElement;
  App: ComponentType<Record<string, unknown>>;
  props: { initialPage: { props: Record<string, unknown> } };
}

// app.tsx boots Inertia at module scope. Capture the real config instead of
// discarding it, so the tests below exercise the actual `setup` wiring (F2):
// dropping <ContractGate> from setup would fail them.
const captured = vi.hoisted(() => ({
  setup: undefined as ((args: MountArgs) => void) | undefined,
}));

vi.mock("@inertiajs/react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@inertiajs/react")>();
  return {
    ...actual,
    createInertiaApp: vi.fn((config: { setup?: (args: MountArgs) => void }) => {
      captured.setup = config.setup;
    }),
  };
});

import { ContractGate, checkContractVersion } from "./app";

const mounted: HTMLElement[] = [];

afterEach(() => {
  for (const el of mounted) el.remove();
  mounted.length = 0;
});

/** Invoke the real setup callback with a page whose shared props are `pageProps`. */
function mountInitialPage(pageProps: Record<string, unknown>): HTMLElement {
  const el = document.createElement("div");
  document.body.appendChild(el);
  mounted.push(el);
  const App = () => <div>admin page</div>;
  expect(captured.setup).toBeTypeOf("function");
  act(() => {
    captured.setup!({ el, App, props: { initialPage: { props: pageProps } } });
  });
  return el;
}

describe("checkContractVersion", () => {
  it("accepts the version this UI was built against", () => {
    expect(checkContractVersion({ contractVersion: CONTRACT_VERSION })).toEqual({
      ok: true,
      version: CONTRACT_VERSION,
    });
  });

  it("flags a missing contractVersion", () => {
    expect(checkContractVersion({})).toMatchObject({ ok: false, reason: "missing", expected: CONTRACT_VERSION });
    expect(checkContractVersion(undefined)).toMatchObject({ ok: false, reason: "missing" });
  });

  it("flags a non-numeric contractVersion as invalid instead of trusting it", () => {
    expect(checkContractVersion({ contractVersion: String(CONTRACT_VERSION) })).toMatchObject({
      ok: false,
      reason: "invalid",
      actual: String(CONTRACT_VERSION),
    });
  });

  it("flags a mismatched contractVersion", () => {
    expect(checkContractVersion({ contractVersion: CONTRACT_VERSION + 1 })).toMatchObject({
      ok: false,
      reason: "mismatch",
      expected: CONTRACT_VERSION,
      actual: CONTRACT_VERSION + 1,
    });
  });
});

describe("ContractGate", () => {
  it("renders the admin app when the adapter speaks the same contract", () => {
    render(
      <ContractGate sharedProps={{ contractVersion: CONTRACT_VERSION }}>
        <div>admin page</div>
      </ContractGate>,
    );
    expect(screen.getByText("admin page")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("renders an explicit error screen when contractVersion is missing", () => {
    render(
      <ContractGate sharedProps={{}}>
        <div>admin page</div>
      </ContractGate>,
    );
    expect(screen.queryByText("admin page")).not.toBeInTheDocument();
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(/contract mismatch/i);
    expect(alert).toHaveTextContent(`Expected (UI) contract version: ${CONTRACT_VERSION}`);
    expect(alert).toHaveTextContent(/Received \(adapter\) contract version: missing/);
  });

  it("renders an explicit error screen with both versions on a mismatch", () => {
    const stale = 999;
    render(
      <ContractGate sharedProps={{ contractVersion: stale }}>
        <div>admin page</div>
      </ContractGate>,
    );
    expect(screen.queryByText("admin page")).not.toBeInTheDocument();
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(`Expected (UI) contract version: ${CONTRACT_VERSION}`);
    expect(alert).toHaveTextContent(`Received (adapter) contract version: ${stale}`);
  });
});

/**
 * Wiring tests: they run the real `setup` callback handed to createInertiaApp.
 * Removing <ContractGate> from it (or dropping the gate's props) makes them
 * fail, which the isolated ContractGate tests above cannot detect.
 */
describe("Inertia boot wiring (F2)", () => {
  it("mounts the app when the adapter speaks the same contract", () => {
    const el = mountInitialPage({ contractVersion: CONTRACT_VERSION });
    expect(within(el).getByText("admin page")).toBeInTheDocument();
    expect(within(el).queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows the error screen instead of the app when contractVersion is missing", () => {
    const el = mountInitialPage({});
    expect(within(el).queryByText("admin page")).not.toBeInTheDocument();
    const alert = within(el).getByRole("alert");
    expect(alert).toHaveTextContent(/contract mismatch/i);
    expect(alert).toHaveTextContent(/Received \(adapter\) contract version: missing/);
  });

  it("shows the error screen instead of the app on a mismatched contractVersion", () => {
    const el = mountInitialPage({ contractVersion: CONTRACT_VERSION + 1 });
    expect(within(el).queryByText("admin page")).not.toBeInTheDocument();
    expect(within(el).getByRole("alert")).toHaveTextContent(
      `Received (adapter) contract version: ${CONTRACT_VERSION + 1}`,
    );
  });

  it("shows the error screen instead of the app on a non-numeric contractVersion", () => {
    const el = mountInitialPage({ contractVersion: String(CONTRACT_VERSION) });
    expect(within(el).queryByText("admin page")).not.toBeInTheDocument();
    expect(within(el).getByRole("alert")).toHaveTextContent(
      `Received (adapter) contract version: invalid ("${CONTRACT_VERSION}")`,
    );
  });
});
