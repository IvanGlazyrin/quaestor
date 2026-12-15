import type { WidgetProps } from "./widget-registry";
/** Rich text editor (TipTap + StarterKit) storing HTML. */
export declare function RichTextWidget({ value, onChange, onBlur, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element | null;
/** Markdown source editor (CodeMirror with markdown highlighting). */
export declare function MarkdownWidget(props: WidgetProps<string>): import("react").JSX.Element;
/** Code editor (CodeMirror 6) with language highlighting. */
export declare function CodeEditorWidget(props: WidgetProps<string>): import("react").JSX.Element;
/** Color picker. */
export declare function ColorPickerWidget({ value, onChange, onBlur, disabled, readonly, name }: WidgetProps<string>): import("react").JSX.Element;
/** Tag list: array of strings. */
export declare function TagListWidget({ value, onChange, disabled, readonly, name, schema }: WidgetProps<string[]>): import("react").JSX.Element;
