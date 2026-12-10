/** ResourceForm page (GET /admin/{resource}/create | /{id}/edit). */
import { AppLayout } from "@/layout/AppLayout";
import { FormEngine } from "@/engines/form/FormEngine";
import { translate } from "@/lib/i18n";
import type { FormProps, NavigationGroup } from "@quaestor/spec";

export interface ResourceFormProps extends FormProps {
  navigation?: NavigationGroup[];
  permissions?: string[];
  currentUrl?: string;
}

export default function ResourceForm(props: ResourceFormProps) {
  const { resource, navigation, permissions, currentUrl, breadcrumbs, baseUrl, mode, flash } = props;
  const t = (key: string, params?: Record<string, string | number>) =>
    translate(key, params, props.translations, props.locale);
  return (
    <AppLayout
      title="Quaestor"
      navigation={navigation}
      permissions={permissions}
      currentUrl={currentUrl}
      flash={flash}
      navigationConfig={props.navigationConfig}
      branding={props.branding}
      locale={props.locale}
      translations={props.translations}
      breadcrumbs={
        breadcrumbs ?? [
          { label: resource.label, url: baseUrl },
          { label: mode === "edit" ? t("form.editTitle") : t("form.createTitle") },
        ]
      }
    >
      <div className="mb-4">
        <h1 className="text-2xl font-semibold">
          {mode === "edit"
            ? t("form.editHeading", { resource: resource.label })
            : t("form.newTitle", { resource: resource.label })}
        </h1>
      </div>
      <FormEngine {...props} cancelUrl={baseUrl} locale={props.locale} translations={props.translations} />
    </AppLayout>
  );
}
