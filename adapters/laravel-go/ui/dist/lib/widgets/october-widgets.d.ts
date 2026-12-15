import type { WidgetProps } from "./widget-registry";
export declare function SectionWidget({ schema, name }: WidgetProps): import("react").JSX.Element;
export declare function PartialWidget({ value, name, schema }: WidgetProps): import("react").JSX.Element;
export declare function CheckboxListWidget({ value, onChange, schema, disabled, readonly, name, options }: WidgetProps<string[]>): import("react").JSX.Element;
export declare function BalloonSelectorWidget(props: WidgetProps<string[]>): import("react").JSX.Element;
export declare function HintWidget({ schema }: WidgetProps): import("react").JSX.Element;
export declare function HtmlWidget({ value, schema }: WidgetProps): import("react").JSX.Element;
export declare function ButtonWidget({ schema, disabled }: WidgetProps): import("react").JSX.Element;
export declare function AttachWidget({ value, onChange, schema, disabled, readonly, name, uploadUrl, resourceName }: WidgetProps): import("react").JSX.Element;
