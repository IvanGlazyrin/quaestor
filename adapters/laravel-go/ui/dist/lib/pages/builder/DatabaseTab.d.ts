import type { TableInfo } from "@quaestor/spec";
export declare function DatabaseTab({ api, initialTables, onUseTable }: {
    api: string;
    initialTables: TableInfo[];
    onUseTable: (t: TableInfo) => void;
}): import("react").JSX.Element;
