import type { ResourceSchema, TableInfo } from "@quaestor/spec";
export declare function clone<T>(v: T): T;
export declare function replace<T>(arr: T[], i: number, v: T): T[];
export declare function sampleRecord(res: ResourceSchema): Record<string, unknown>;
export declare function resourceFromTable(table: TableInfo): ResourceSchema;
