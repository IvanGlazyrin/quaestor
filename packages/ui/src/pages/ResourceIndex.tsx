/** ResourceIndex page (GET /admin/{resource}). */
import { AppLayout } from "@/layout/AppLayout";
import { ListEngine } from "@/engines/list/ListEngine";
import type { ListProps, NavigationGroup } from "@quaestor/spec";

export interface ResourceIndexProps extends ListProps {
  navigation?: NavigationGroup[];
  permissions?: string[];
  currentUrl?: string;
}

export default function ResourceIndex(props: ResourceIndexProps) {
  const { resource, navigation, permissions, currentUrl, breadcrumbs, baseUrl, relationOptions, flash } = props;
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
      breadcrumbs={breadcrumbs ?? [{ label: resource.label, url: baseUrl }]}
    >
      <div className="mb-4">
        <h1 className="text-2xl font-semibold">{resource.label}</h1>
      </div>
      <ListEngine
        {...props}
        relationOptions={relationOptions}
        locale={props.locale}
        translations={props.translations}
      />
    </AppLayout>
  );
}
