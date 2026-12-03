import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import Builder from "./Builder";

describe("Builder page", () => {
  it("renders Database / Resource / Navigation tabs", () => {
    render(<Builder environment="local" tables={[]} />);
    expect(screen.getByText("Database")).toBeInTheDocument();
    expect(screen.getByText("Resource")).toBeInTheDocument();
    expect(screen.getByText(/Navigation & Permissions/)).toBeInTheDocument();
  });
});
