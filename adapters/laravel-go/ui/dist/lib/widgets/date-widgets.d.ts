import type { WidgetProps } from "./widget-registry";
export declare function DateWidget({ value, onChange, onBlur, disabled, readonly, name, schema }: WidgetProps<string>): import("react").JSX.Element;
export declare function DateTimeWidget({ value, onChange, onBlur, disabled, readonly, name, schema }: WidgetProps<string>): import("react").JSX.Element;
export declare function TimeWidget({ value, onChange, onBlur, disabled, readonly, name, schema }: WidgetProps<string>): import("react").JSX.Element;
export interface DateRangeValue {
    from: string;
    to: string;
}
/** Accept the shapes the backend/October may send: "from|to", {from,to}, [from,to]. */
export declare function parseDateRange(value: unknown): DateRangeValue;
export declare function formatDateRange({ from, to }: DateRangeValue): string;
/**
 * Date range picker. The value round-trips as "from|to" (the same scalar
 * string format list filters serialize), so it stays safe for SQL columns;
 * object and array shapes are accepted on input. Only complete ranges are
 * emitted: an in-progress pick or a cleared range collapses to "".
 */
export declare function DateRangeWidget({ value, onChange, disabled, readonly, name, schema }: WidgetProps): import("react").JSX.Element;
