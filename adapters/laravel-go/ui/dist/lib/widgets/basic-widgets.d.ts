import type { WidgetProps } from "./widget-registry";
import type { SelectOption } from "@quaestor/spec";
export declare function TextWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element;
/** Email input (`type="email"`), same contract as text. */
export declare function EmailWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element;
/** URL input (`type="url"`), same contract as text. */
export declare function UrlWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element;
export declare function PasswordWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element;
export declare function TextareaWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element;
export declare function NumberWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<number | string>): import("react").JSX.Element;
export declare function SwitchWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<boolean>): import("react").JSX.Element;
export declare function CheckboxWidget({ value, onChange, schema, disabled, readonly, name }: WidgetProps<boolean>): import("react").JSX.Element;
export declare function HiddenWidget({ value, name }: WidgetProps): import("react").JSX.Element;
/** Radix forbids an empty SelectItem value; the empty option renders under this sentinel. */
export declare const EMPTY_SELECT_VALUE = "__empty__";
/** Prepend the configured empty option (Radix-safe list). */
export declare function withEmptyOption(opts: SelectOption[], emptyOption?: string): SelectOption[];
export declare function SelectWidget({ value, onChange, schema, disabled, readonly, name, options }: WidgetProps<string | number>): import("react").JSX.Element;
export declare function RadioWidget({ value, onChange, schema, disabled, readonly, name, options }: WidgetProps<string | number>): import("react").JSX.Element;
/** Fallback custom widget placeholder when none registered. */
export declare function CustomFallbackWidget({ value, name, schema }: WidgetProps): import("react").JSX.Element;
