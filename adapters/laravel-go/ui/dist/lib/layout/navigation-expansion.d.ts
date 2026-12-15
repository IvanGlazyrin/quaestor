/** Active-branch expansion shared by desktop, mobile and top navigation. */
import type { NavigationGroup } from "@quaestor/spec";
export declare function collectActiveBranchIds(groups: NavigationGroup[], currentUrl: string | undefined, permissions: Set<string>, tree?: boolean): string[];
