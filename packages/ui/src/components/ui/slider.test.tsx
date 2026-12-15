import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { Slider } from "./slider";

/**
 * Radix puts role="slider" on the Thumb, so a label passed to Root never names
 * the control the user actually focuses.
 */
describe("Slider", () => {
  it("forwards the accessible name to the thumb", () => {
    render(<Slider aria-label="Громкость" defaultValue={[25]} />);

    const thumb = screen.getByRole("slider", { name: "Громкость" });
    expect(thumb).toHaveAttribute("aria-valuenow", "25");
  });

  it("forwards aria-describedby to the thumb", () => {
    render(<Slider aria-label="Громкость" aria-describedby="volume-help" defaultValue={[25]} />);

    expect(screen.getByRole("slider")).toHaveAttribute("aria-describedby", "volume-help");
  });
});
