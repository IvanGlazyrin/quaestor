/** ResourceForm page (GET /admin/{resource}/create | /{id}/edit). */
import { AppLayout } from "@/layout/AppLayout";
import { FormEngine } from "@/engines/form/FormEngine";
import type { FormProps, NavigationGroup } from "@quaestor/spec";

export interface ResourceFormProps extends FormProps {
  navigation?: NavigationGroup[];
  permissions?: string[];
  currentUrl?: string;
}

export default function ResourceForm(props: ResourceFormProps) {
  const { resource, navigation, permissions, currentUrl, breadcrumbs, baseUrl, mode, flash } = props;
  return (
    <AppLayout
      title="Quaestor"
      navigation={navigation}
      permissions={permissions}
      currentUrl={currentUrl}
      flash={flash}
      navigationConfig={props.navigationConfig}
      branding={props.branding}
      breadcrumbs={
        breadcrumbs ?? [
          { label: resource.label, url: baseUrl },
          { label: mode === "edit" ? "Редактирование" : "Создание" },
        ]
      }
    >
      <div className="mb-4">
        <h1 className="text-2xl font-semibold">{mode === "edit" ? `Редактирование: ${resource.label}` : `Новый ${resource.label}`}</h1>
      </div>
      <FormEngine {...props} cancelUrl={baseUrl} />
    </AppLayout>
  );
}
