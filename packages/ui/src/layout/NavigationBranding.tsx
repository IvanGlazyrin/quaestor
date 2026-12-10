import type { NavigationBranding as NavigationBrandingConfig } from "@quaestor/spec";
import { cn } from "@/lib/utils";
import { NavigationIcon, NavigationLink } from "./NavigationTree";
import { safeAssetUrl } from "./navigation";

export function NavigationBranding({
  branding,
  title,
  onNavigate,
}: {
  branding?: NavigationBrandingConfig;
  title: string;
  /** Called for in-Sheet navigation; used to close mobile drawers. */
  onNavigate?: () => void;
}) {
  const safeBranding = branding ?? {};
  const displayTitle = nonBlank(safeBranding.title)
    ? safeBranding.title
    : nonBlank(title)
      ? title
      : "Quaestor";
  const logoUrl = safeAssetUrl(safeBranding.logoUrl);

  return (
    <NavigationLink href={safeBranding.href} className={cn("quaestor-brand")} onNavigate={onNavigate}>
      {logoUrl ? (
        <img
          src={logoUrl}
          alt={safeBranding.logoAlt ?? ""}
          className="quaestor-brand-logo"
          aria-hidden={safeBranding.logoAlt ? undefined : true}
        />
      ) : safeBranding.icon ? (
        <NavigationIcon name={safeBranding.icon} className="quaestor-brand-icon" />
      ) : null}
      <span className="quaestor-brand-title truncate">{displayTitle}</span>
    </NavigationLink>
  );
}

function nonBlank(value: unknown): value is string {
  return typeof value === "string" && value.trim().length > 0;
}
