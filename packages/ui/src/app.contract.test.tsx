/**
 * Inertia contract gate: the embedded app must never boot silently against an
 * adapter that speaks a different contract version (RISK_REGISTER R21).
 */
import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { CONTRACT_VERSION } from "@quaestor/spec";

// app.tsx boots Inertia at module scope; stub only the boot call so the file
// can be imported for its exported gate without mounting a real app.
vi.mock("@inertiajs/react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@inertiajs/react")>();
  return { ...actual, createInertiaApp: vi.fn() };
});

import { ContractGate, checkContractVersion } from "./app";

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

  it("flags a non-numeric contractVersion instead of trusting it", () => {
    expect(checkContractVersion({ contractVersion: String(CONTRACT_VERSION) })).toMatchObject({
      ok: false,
      reason: "missing",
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
