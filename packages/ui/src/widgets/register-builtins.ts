/** Register all built-in widgets on the global registry. */
import { widgetRegistry } from "./widget-registry";
import {
  TextWidget,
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
import { DateWidget, DateTimeWidget, TimeWidget } from "./date-widgets";
import { RelationWidget } from "./relation-widget";
import { FileUploadWidget } from "./fileupload-widget";
import { RepeaterWidget } from "./repeater-widget";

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
    .register("radio", RadioWidget)
    .register("date", DateWidget)
    .register("datetime", DateTimeWidget)
    .register("time", TimeWidget)
    .register("relation", RelationWidget)
    .register("fileupload", FileUploadWidget)
    .register("repeater", RepeaterWidget)
    .register("custom", CustomFallbackWidget);
}

// Register eagerly on import.
registerBuiltinWidgets();
