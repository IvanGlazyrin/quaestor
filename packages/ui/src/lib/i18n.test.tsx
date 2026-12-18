import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { I18nProvider, useT, translate } from "./i18n";
import { Breadcrumb, BreadcrumbEllipsis, BreadcrumbItem, BreadcrumbList } from "@/components/ui/breadcrumb";

function Probe() {
  const t = useT();
  return (
    <span>
      {t("common.save")} / {t("relation.manage", { relation: "теги" })}
    </span>
  );
}

describe("i18n", () => {
  it("defaults to Russian", () => {
    expect(translate("common.save")).toBe("Сохранить");
    expect(translate("relation.manage", { relation: "теги" })).toBe("Управлять теги");
  });

  it("supports the English dictionary", () => {
    expect(translate("common.save", undefined, undefined, "en")).toBe("Save");
    expect(translate("relation.manage", { relation: "tags" }, undefined, "en-US")).toBe("Manage tags");
  });

  it("applies overrides by key and by Russian source text", () => {
    expect(translate("common.save", undefined, { "common.save": "Применить" })).toBe("Применить");
    expect(translate("common.save", undefined, { Сохранить: "Применить" })).toBe("Применить");
  });

  it("finds source-text overrides in non-Russian locales", () => {
    expect(translate("common.save", undefined, { Сохранить: "Применить" }, "en")).toBe("Применить");
  });

  it("does not re-substitute placeholders inside parameter values", () => {
    expect(translate("common.range", { from: "{total}", to: 1, total: 5 })).toBe("{total}–1 из 5");
  });

  it("provides translations through the React context", () => {
    render(
      <I18nProvider locale="en" translations={{ "relation.manage": "Edit {relation}" }}>
        <Probe />
      </I18nProvider>,
    );
    expect(screen.getByText("Save / Edit теги")).toBeInTheDocument();
  });

  it("keeps unknown keys visible instead of dropping them", () => {
    expect(translate("no.such.key")).toBe("no.such.key");
  });

  it("localizes the breadcrumb landmark and ellipsis in English (N1)", () => {
    render(
      <I18nProvider locale="en">
        <Breadcrumb>
          <BreadcrumbList>
            <BreadcrumbItem>
              <BreadcrumbEllipsis />
            </BreadcrumbItem>
          </BreadcrumbList>
        </Breadcrumb>
      </I18nProvider>,
    );
    expect(screen.getByRole("navigation", { name: "Breadcrumb" })).toBeInTheDocument();
    expect(screen.getByText("More")).toBeInTheDocument();
  });

  it("defaults the breadcrumb landmark and ellipsis to Russian (N1)", () => {
    render(
      <Breadcrumb>
        <BreadcrumbList>
          <BreadcrumbItem>
            <BreadcrumbEllipsis />
          </BreadcrumbItem>
        </BreadcrumbList>
      </Breadcrumb>,
    );
    expect(screen.getByRole("navigation", { name: "Навигационная цепочка" })).toBeInTheDocument();
    expect(screen.getByText("Ещё")).toBeInTheDocument();
  });
});
