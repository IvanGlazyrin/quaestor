/** Form-level summary for server errors that have no field to render next to (F05). */
import type { ServerErrorEntry } from "./apply-server-errors";
export declare function FormErrorSummary({ errors }: {
    errors: ServerErrorEntry[];
}): import("react").JSX.Element | null;
