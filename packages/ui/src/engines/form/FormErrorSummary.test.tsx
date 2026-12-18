/** R16: the form-level error summary is user-facing text and follows the locale. */
import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { I18nProvider } from "@/lib/i18n";
import { FormErrorSummary } from "./FormErrorSummary";

const errors = [{ field: "message", message: "Server exploded" }];

describe("FormErrorSummary i18n", () => {
  it("renders the Russian title by default", () => {
    render(<FormErrorSummary errors={errors} />);
    expect(screen.getByText("Не удалось сохранить форму")).toBeInTheDocument();
  });

  it("renders the English title without Cyrillic under the en locale", () => {
    const { container } = render(
      <I18nProvider locale="en">
        <FormErrorSummary errors={errors} />
      </I18nProvider>,
    );
    expect(screen.getByText("Could not save the form")).toBeInTheDocument();
    expect(container.textContent).not.toMatch(/[А-Яа-яЁё]/);
  });

  it("renders nothing without errors", () => {
    const { container } = render(<FormErrorSummary errors={[]} />);
    expect(container).toBeEmptyDOMElement();
  });
});
