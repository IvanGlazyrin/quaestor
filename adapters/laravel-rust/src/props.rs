//! Inertia props that implement `spec/inertia-contract.ts`: shared props,
//! the navigation tree, and the `ResourceIndex` / `ResourceForm` page props.

use serde::Serialize;

use crate::query::{ListQuery, PaginatedRecords};
use crate::relation::RelationData;
use crate::schema::Resource;

/// Wire contract version between adapters and the UI build
/// (`CONTRACT_VERSION` in `spec/inertia-contract.ts`). The UI refuses to boot
/// when a shared prop is missing or different.
pub const CONTRACT_VERSION: u32 = 1;

/// Default admin base URL, matching the Go adapter's `Adapter.BaseURL`.
pub const DEFAULT_ADMIN_URL: &str = "/admin";

/// One navigation group, as the UI expects it in the `navigation` shared prop.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct NavigationGroup {
    pub label: String,
    pub items: Vec<NavigationItem>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub order: Option<i32>,
}

/// One resource link inside a navigation group.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct NavigationItem {
    pub resource: String,
    pub label: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
    pub url: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub permission: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub order: Option<i32>,
}

/// Build the navigation tree from loaded resources.
///
/// Resources are grouped by `navigation.group` (default `General`) and sorted
/// by `navigation.order`, then label. Resources with `navigation.hidden` are
/// left out. The item URL is `navigation.url` when set, else `{base}/{resource}`.
#[must_use]
pub fn navigation(resources: &[Resource], base_url: &str) -> Vec<NavigationGroup> {
    let base = base_url.trim_end_matches('/');
    let mut groups: Vec<NavigationGroup> = Vec::new();

    for resource in resources {
        let navigation = resource.navigation.clone().unwrap_or_default();
        if navigation.hidden {
            continue;
        }

        let item = NavigationItem {
            resource: resource.resource.clone(),
            label: resource.label.clone(),
            icon: resource.icon.clone(),
            url: navigation
                .url
                .clone()
                .unwrap_or_else(|| format!("{base}/{}", resource.resource)),
            permission: permission_key(resource, "view").map(str::to_owned),
            order: Some(navigation.order),
        };
        let label = navigation.group.unwrap_or_else(|| "General".to_owned());

        match groups.iter_mut().find(|group| group.label == label) {
            Some(group) => {
                group.order = Some(
                    group
                        .order
                        .map_or(navigation.order, |order| order.min(navigation.order)),
                );
                group.items.push(item);
            }
            None => groups.push(NavigationGroup {
                label,
                items: vec![item],
                order: Some(navigation.order),
            }),
        }
    }

    for group in &mut groups {
        group.items.sort_by(|a, b| {
            a.order
                .cmp(&b.order)
                .then_with(|| a.label.cmp(&b.label))
                .then_with(|| a.resource.cmp(&b.resource))
        });
    }
    groups.sort_by(|a, b| a.order.cmp(&b.order).then_with(|| a.label.cmp(&b.label)));
    groups
}

/// The permission key required for `action` on `resource`, if the schema
/// declares one.
#[must_use]
pub fn permission_key<'a>(resource: &'a Resource, action: &str) -> Option<&'a str> {
    let permissions = &resource.permissions;
    match action {
        "view" => permissions.view.as_deref(),
        "manage" => permissions.manage.as_deref(),
        "create" => permissions
            .model_create
            .as_deref()
            .or(permissions.manage.as_deref()),
        "update" => permissions
            .model_update
            .as_deref()
            .or(permissions.manage.as_deref()),
        "delete" => permissions
            .model_delete
            .as_deref()
            .or(permissions.manage.as_deref()),
        _ => None,
    }
}

/// The October-style `model*` permission key for `action` on `resource`
/// (`modelView`, `modelCreate`, ...), if the schema declares one.
#[must_use]
pub fn model_permission_key<'a>(resource: &'a Resource, action: &str) -> Option<&'a str> {
    let permissions = &resource.permissions;
    match action {
        "view" => permissions.model_view.as_deref(),
        "create" => permissions.model_create.as_deref(),
        "update" => permissions.model_update.as_deref(),
        "delete" => permissions.model_delete.as_deref(),
        _ => None,
    }
}

/// Props for the `ResourceIndex` page (`GET /admin/{resource}`).
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ListPageProps {
    pub resource: Resource,
    pub records: PaginatedRecords,
    pub query: ListQuery,
    pub base_url: String,
    pub can_manage: bool,
    pub can_view: bool,
    pub can_create: bool,
    pub can_update: bool,
    pub can_delete: bool,
}

/// Props for the `ResourceForm` page (`GET .../create` and `GET .../{id}/edit`).
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct FormPageProps {
    pub resource: Resource,
    pub record: Option<serde_json::Value>,
    /// `create`, `edit`, or `preview`.
    pub mode: String,
    pub submit_url: String,
    /// `post`, `put`, or `patch`.
    pub method: String,
    pub base_url: String,
    pub can_manage: bool,
    pub can_create: bool,
    pub can_update: bool,
    /// Preloaded relation-manager data (attached + available), keyed by the
    /// form field name. Empty on create pages and for resources without
    /// relation managers.
    #[serde(skip_serializing_if = "std::collections::BTreeMap::is_empty")]
    pub relation_managers: std::collections::BTreeMap<String, RelationData>,
}

#[cfg(test)]
mod tests {
    use super::*;

    fn resources() -> Vec<Resource> {
        ["b", "a", "hidden"]
            .iter()
            .map(|name| Resource {
                resource: (*name).to_owned(),
                table: (*name).to_owned(),
                label: name.to_uppercase(),
                permissions: crate::schema::Permissions {
                    view: Some(format!("{name}.view")),
                    ..Default::default()
                },
                navigation: Some(crate::schema::Navigation {
                    group: Some(if *name == "b" {
                        "Zeta".to_owned()
                    } else {
                        "Alpha".to_owned()
                    }),
                    order: if *name == "a" { 1 } else { 5 },
                    hidden: *name == "hidden",
                    ..Default::default()
                }),
                ..Resource::default()
            })
            .collect()
    }

    #[test]
    fn navigation_groups_sorts_and_hides() {
        let groups = navigation(&resources(), "/admin/");
        assert_eq!(groups.len(), 2);
        assert_eq!(groups[0].label, "Alpha");
        assert_eq!(groups[0].items[0].resource, "a");
        assert_eq!(groups[0].items[0].url, "/admin/a");
        assert_eq!(groups[0].items[0].permission.as_deref(), Some("a.view"));
        assert_eq!(groups[1].label, "Zeta");
        assert_eq!(groups[1].items[0].resource, "b");
        assert!(
            groups
                .iter()
                .all(|group| group.items.iter().all(|item| item.resource != "hidden"))
        );
    }

    #[test]
    fn navigation_url_override_wins() {
        let mut resources = resources();
        resources[0].navigation.as_mut().unwrap().url = Some("/custom".into());
        let groups = navigation(&resources, "/admin");
        let urls: Vec<&str> = groups
            .iter()
            .flat_map(|group| group.items.iter())
            .map(|item| item.url.as_str())
            .collect();
        assert!(urls.contains(&"/custom"));
    }

    #[test]
    fn permission_keys_follow_the_schema() {
        let mut resource = resources().remove(1);
        assert_eq!(permission_key(&resource, "view"), Some("a.view"));
        assert_eq!(permission_key(&resource, "manage"), None);
        assert_eq!(permission_key(&resource, "other"), None);
        resource.permissions.manage = Some("a.manage".into());
        assert_eq!(permission_key(&resource, "manage"), Some("a.manage"));
    }
}
