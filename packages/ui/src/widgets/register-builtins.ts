/** Register all built-in widgets on the global registry. */
import { widgetRegistry } from "./widget-registry";
import {
  TextWidget,
  UrlWidget,
  EmailWidget,
  PasswordWidget,
  TextareaWidget,
  NumberWidget,
  SwitchWidget,
  CheckboxWidget,
  HiddenWidget,
  SelectWidget,
  RadioWidget,
  CustomFallbackWidget,
} from "./basic-widgets";
import { DateWidget, DateTimeWidget, TimeWidget, DateRangeWidget } from "./date-widgets";
import { AutocompleteWidget, OtpWidget, ProgressWidget, SegmentedWidget, SliderWidget } from "./shadcn-widgets";
import { RelationWidget } from "./relation-widget";
import { FileUploadWidget } from "./fileupload-widget";
import { RepeaterWidget } from "./repeater-widget";
import { NestedFormWidget } from "./nested-form-widget";
import { RichTextWidget, MarkdownWidget, CodeEditorWidget, ColorPickerWidget, TagListWidget } from "./extra-widgets";
import {
  SectionWidget,
  PartialWidget,
  CheckboxListWidget,
  BalloonSelectorWidget,
  HintWidget,
  HtmlWidget,
  ButtonWidget,
  AttachWidget,
} from "./october-widgets";

let registered = false;

export function registerBuiltinWidgets(): void {
  if (registered) return;
  registered = true;

  widgetRegistry
    .register("text", TextWidget)
    .register("email", EmailWidget)
    .register("password", PasswordWidget)
    .register("textarea", TextareaWidget)
    .register("number", NumberWidget)
    .register("switch", SwitchWidget)
    .register("checkbox", CheckboxWidget)
    .register("hidden", HiddenWidget)
    .register("select", SelectWidget)
    .register("dropdown", SelectWidget)
    .register("radio", RadioWidget)
    .register("date", DateWidget)
    .register("datetime", DateTimeWidget)
    .register("time", TimeWidget)
    .register("datepicker", DateWidget)
    .register("daterange", DateRangeWidget)
    .register("autocomplete", AutocompleteWidget)
    .register("slider", SliderWidget)
    .register("progress", ProgressWidget)
    .register("otp", OtpWidget)
    .register("segmented", SegmentedWidget)
    .register("relation", RelationWidget)
    .register("fileupload", FileUploadWidget)
    .register("repeater", RepeaterWidget)
    .register("nestedform", NestedFormWidget)
    .register("richtext", RichTextWidget)
    .register("markdown", MarkdownWidget)
    .register("codeeditor", CodeEditorWidget)
    .register("colorpicker", ColorPickerWidget)
    .register("taglist", TagListWidget)
    .register("section", SectionWidget)
    .register("partial", PartialWidget)
    .register("checkboxlist", CheckboxListWidget)
    .register("balloon-selector", BalloonSelectorWidget)
    .register("hint", HintWidget)
    .register("html", HtmlWidget)
    .register("button", ButtonWidget)
    .register("url", UrlWidget)
    .register("attach", AttachWidget)
    .register("attachOne", AttachWidget)
    .register("attachMany", AttachWidget)
    .register("media", AttachWidget)
    .register("markup", HtmlWidget)
    .register("custom", CustomFallbackWidget);
}

// Register eagerly on import.
registerBuiltinWidgets();
