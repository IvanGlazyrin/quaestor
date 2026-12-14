/** Active-branch expansion shared by desktop, mobile and top navigation. */
import type { NavigationGroup, NavigationItem } from "@quaestor/spec";
import { itemContainsCurrent, navigationItemId } from "./navigation";

export function collectActiveBranchIds(
  groups: NavigationGroup[],
  currentUrl: string | undefined,
  permissions: Set<string>,
  tree = true,
): string[] {
  if (!tree || !currentUrl) return [];
  const ids: string[] = [];
  const perms = permissions ?? new Set<string>();

  function visit(item: NavigationItem, path: string, ancestors: NavigationItem[] = []): void {
    if (!item || ancestors.includes(item)) return;
    const children = Array.isArray(item.children) ? item.children : [];
    if (children.length === 0) return;
    if (itemContainsCurrent(item, currentUrl, perms)) ids.push(navigationItemId(item, path));
    const nextAncestors = [...ancestors, item];
    for (let childIndex = 0; childIndex < children.length; childIndex += 1) {
      const child = children[childIndex];
      if (child) visit(child, `${path}.${childIndex}`, nextAncestors);
    }
  }

  // Logical paths omit the rendering surface; expansion is shared across desktop/mobile/top.
  for (let groupIndex = 0; groupIndex < groups.length; groupIndex += 1) {
    const group = groups[groupIndex];
    if (!group) continue;
    const items = Array.isArray(group.items) ? group.items : [];
    for (let itemIndex = 0; itemIndex < items.length; itemIndex += 1) {
      const item = items[itemIndex];
      if (item) visit(item, `${groupIndex}.${itemIndex}`);
    }
  }
  return [...new Set(ids)];
}
