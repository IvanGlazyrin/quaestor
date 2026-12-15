import type { WidgetProps } from "./widget-registry";
/** Searchable select (combobox) for long option lists. */
export declare function AutocompleteWidget({ value, onChange, schema, disabled, readonly, name, options }: WidgetProps<string | number>): import("react").JSX.Element;
/** Range slider with a numeric readout; honors min/max/step from the schema. */
export declare function SliderWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<number | string>): import("react").JSX.Element;
/** Read-only progress display of a 0-100 value; out-of-range input is clamped. */
export declare function ProgressWidget({ value, schema, name }: WidgetProps<number | string>): import("react").JSX.Element;
/** One-time-code input; slot count from `props.length` (default 6). */
export declare function OtpWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element;
/** Segmented control (toggle group) sharing the radio options contract. */
export declare function SegmentedWidget({ value, onChange, schema, disabled, readonly, name, options }: WidgetProps<string | number>): import("react").JSX.Element;
