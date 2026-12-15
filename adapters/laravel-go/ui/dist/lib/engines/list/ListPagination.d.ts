import type { Paginated, ResourceRecord } from "@quaestor/spec";
export declare function ListPagination({ records, page, perPage, perPageOptions, onPage, onPerPage, }: {
    records: Paginated<ResourceRecord>;
    page: number;
    perPage?: number;
    perPageOptions?: number[];
    onPage: (page: number) => void;
    onPerPage?: (perPage: number) => void;
}): import("react").JSX.Element;
