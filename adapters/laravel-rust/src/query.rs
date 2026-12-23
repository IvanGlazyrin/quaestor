//! Normalized list queries and their translation into Laravel query-builder
//! queries, plus paginated records for Inertia props.

use std::collections::BTreeMap;

use laravel::db::{Builder, Condition, Connection, Row, any, col};
use serde::Serialize;

use crate::schema::{Filter, Resource, is_valid_identifier, walk_filters};

/// Page size when neither the request nor the schema sets one.
pub const DEFAULT_PER_PAGE: u32 = 15;
/// Hard cap on `perPage` for normal list requests (October-style adapters use
/// a separate, larger limit for exports).
pub const DEFAULT_PER_PAGE_CAP: u32 = 500;

/// The normalized, sanitized list request echoed back in the `query` prop.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ListQuery {
    pub page: u32,
    pub per_page: u32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sort: Option<String>,
    pub dir: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub search: Option<String>,
    pub filters: BTreeMap<String, String>,
}

impl Default for ListQuery {
    fn default() -> Self {
        Self {
            page: 1,
            per_page: DEFAULT_PER_PAGE,
            sort: None,
            dir: "asc".to_owned(),
            search: None,
            filters: BTreeMap::new(),
        }
    }
}

impl ListQuery {
    /// Parse and normalize a raw query string (`?page=2&perPage=50&...`)
    /// against the resource schema.
    ///
    /// Only schema-declared filter names and sortable fields survive; page
    /// size is capped at `per_page_cap`, and the schema's `defaultSort` fills
    /// in when the request asks for nothing sortable.
    #[must_use]
    pub fn parse(raw: &str, resource: &Resource, per_page_cap: u32) -> Self {
        let mut query = Self::default();

        if let Some(list) = &resource.list {
            if let Some(size) = list.page_size() {
                query.per_page = size;
            }
            if let Some((field, dir)) = list.default_sort() {
                query.sort = Some(field);
                query.dir = dir;
            }
        }

        let pairs: BTreeMap<String, String> = serde_urlencoded::from_str(raw).unwrap_or_default();
        let mut requested_sort = None;
        let mut requested_dir = None;

        for (key, value) in pairs {
            match key.as_str() {
                "page" => {
                    if let Ok(page) = value.parse() {
                        query.page = page;
                    }
                }
                "perPage" | "per_page" => {
                    if let Ok(size) = value.parse() {
                        query.per_page = size;
                    }
                }
                "sort" => requested_sort = Some(value),
                "dir" => requested_dir = Some(value.to_ascii_lowercase()),
                "search" => {
                    let search = value.trim();
                    if !search.is_empty() {
                        query.search = Some(search.to_owned());
                    }
                }
                key if key.starts_with("filters[") => {
                    let name = key
                        .trim_start_matches("filters[")
                        .trim_end_matches(']')
                        .trim_end_matches("[]");
                    if !value.is_empty() {
                        query.filters.insert(name.to_owned(), value);
                    }
                }
                _ => {}
            }
        }

        // Only whitelisted sorts survive. A valid request sort wins; an
        // invalid one keeps the schema defaultSort (if it is safe itself).
        if let Some(sort) = requested_sort
            && is_sortable(resource, &sort)
        {
            query.sort = Some(sort);
        }
        query.sort = query.sort.filter(|sort| is_sortable(resource, sort));
        if let Some(dir) = requested_dir
            && (dir == "asc" || dir == "desc")
        {
            query.dir = dir;
        }

        // Filters are whitelisted against the schema (groups included).
        if let Some(list) = &resource.list {
            let allowed: Vec<&str> = walk_filters(&list.filters)
                .into_iter()
                .map(|filter| filter.name.as_str())
                .collect();
            query
                .filters
                .retain(|name, _| allowed.contains(&name.as_str()));
        } else {
            query.filters.clear();
        }

        query.page = query.page.max(1);
        query.per_page = query.per_page.clamp(1, per_page_cap.max(1));
        query
    }
}

/// Whether `field` may be used in `ORDER BY`: a plain identifier that is `id`
/// or a sortable list column. Relation (dotted) names are not whitelisted.
#[must_use]
pub fn is_sortable(resource: &Resource, field: &str) -> bool {
    if !is_valid_identifier(field) {
        return false;
    }
    if field == "id" {
        return true;
    }
    resource.list.as_ref().is_some_and(|list| {
        list.columns
            .iter()
            .any(|column| column.name == field && column.sortable)
    })
}

/// Fields the global search box searches: `list.searchable` plus columns
/// marked `searchable`, deduplicated and restricted to plain identifiers.
#[must_use]
pub fn searchable_fields(resource: &Resource) -> Vec<String> {
    let Some(list) = &resource.list else {
        return Vec::new();
    };

    let mut fields: Vec<String> = list.searchable.clone();
    fields.extend(
        list.columns
            .iter()
            .filter(|column| column.searchable)
            .map(|column| column.name.clone()),
    );
    fields.retain(|field| is_valid_identifier(field));
    fields.sort();
    fields.dedup();
    fields
}

/// Build the list query for `resource` on Laravel's query builder.
///
/// Every identifier comes from the validated schema and every value is bound
/// as a parameter, so request input never reaches the SQL text.
pub fn apply(connection: &Connection, resource: &Resource, query: &ListQuery) -> Builder {
    let mut builder = connection.table(resource.table.as_str());

    if let Some(search) = &query.search {
        let fields = searchable_fields(resource);
        if !fields.is_empty() {
            let pattern = format!("%{search}%");
            builder = builder.filter(any(fields
                .iter()
                .map(|field| col(field.as_str()).like(pattern.clone()))
                .collect::<Vec<_>>()));
        }
    }

    let allowed: BTreeMap<&str, &Filter> = resource
        .list
        .as_ref()
        .map(|list| {
            walk_filters(&list.filters)
                .into_iter()
                .map(|filter| (filter.name.as_str(), filter))
                .collect()
        })
        .unwrap_or_default();

    for (name, value) in &query.filters {
        let Some(filter) = allowed.get(name.as_str()) else {
            continue;
        };
        if let Some(condition) = filter_condition(filter, name, value) {
            builder = builder.filter(condition);
        }
    }

    if let Some(sort) = &query.sort
        && is_sortable(resource, sort)
    {
        builder = builder.order_by(if query.dir == "desc" {
            col(sort.as_str()).desc()
        } else {
            col(sort.as_str()).asc()
        });
    }

    builder
}

fn filter_condition(filter: &Filter, name: &str, value: &str) -> Option<Condition> {
    let column = || col(name);
    match filter.filter_type.as_str() {
        "checkbox" | "switch" => Some(column().eq(matches!(
            value.trim().to_ascii_lowercase().as_str(),
            "1" | "true" | "on" | "yes"
        ))),
        "text" => Some(column().like(format!("%{value}%"))),
        "number" => Some(match value.trim().parse::<i64>() {
            Ok(number) => column().eq(number),
            Err(_) => column().eq(value.to_owned()),
        }),
        "date" => Some(column().ge(value.to_owned())),
        "daterange" => {
            let (from, to) = split_range(value);
            match (from, to) {
                (Some(from), Some(to)) => Some(column().between(from, to)),
                (Some(from), None) => Some(column().ge(from)),
                (None, Some(to)) => Some(column().le(to)),
                (None, None) => None,
            }
        }
        _ => Some(column().eq(value.to_owned())),
    }
}

/// Split a range value written as `from|to` (Go adapter) or `from..to`.
fn split_range(value: &str) -> (Option<String>, Option<String>) {
    let (from, to) = value
        .split_once('|')
        .or_else(|| value.split_once(".."))
        .unwrap_or((value, ""));
    let clean = |part: &str| {
        let part = part.trim();
        (!part.is_empty()).then(|| part.to_owned())
    };
    (clean(from), clean(to))
}

/// The `records` prop: the contract's `Paginated<ResourceRecord>` shape.
#[derive(Debug, Clone, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PaginatedRecords {
    pub data: Vec<serde_json::Value>,
    pub total: u64,
    pub per_page: u32,
    pub current_page: u32,
    pub last_page: u32,
    pub from: Option<u64>,
    pub to: Option<u64>,
}

/// Count matching rows, fetch the requested page, and decode each row to JSON.
pub async fn paginate(
    connection: &Connection,
    resource: &Resource,
    query: &ListQuery,
) -> laravel::Result<PaginatedRecords> {
    let total = apply(connection, resource, query).count().await?;

    let rows: Vec<Row> = apply(connection, resource, query)
        .for_page(u64::from(query.page), u64::from(query.per_page))
        .into_query()
        .select()
        .await?;

    let per_page = u64::from(query.per_page);
    let last_page = total.div_ceil(per_page).max(1);
    let offset = u64::from(query.page.saturating_sub(1)) * per_page;
    let on_page = total > 0 && offset < total;
    let from = on_page.then(|| offset + 1);
    let to = on_page.then(|| (offset + rows.len() as u64).min(total));

    Ok(PaginatedRecords {
        data: rows
            .iter()
            .map(|row| record_to_json(row, resource))
            .collect(),
        total,
        per_page: query.per_page,
        current_page: query.page,
        last_page: u32::try_from(last_page).unwrap_or(u32::MAX),
        from,
        to,
    })
}

/// Decode one database row into a JSON object keyed by column name.
///
/// List column types from the schema guide the decoding (`boolean`/`switch`
/// columns read as booleans); other columns try integer, float, boolean and
/// string in that order. JSON columns decode last. Binary columns are not
/// supported and come back as `null`.
#[must_use]
pub fn record_to_json(row: &Row, resource: &Resource) -> serde_json::Value {
    let hints: BTreeMap<&str, &str> = resource
        .list
        .as_ref()
        .map(|list| {
            list.columns
                .iter()
                .filter_map(|column| Some((column.name.as_str(), column.col_type.as_deref()?)))
                .collect()
        })
        .unwrap_or_default();

    let mut map = serde_json::Map::new();
    for name in row.column_names() {
        map.insert(
            name.to_owned(),
            cell_to_json(row, name, hints.get(name).copied()),
        );
    }
    serde_json::Value::Object(map)
}

pub(crate) fn cell_to_json(row: &Row, name: &str, hint: Option<&str>) -> serde_json::Value {
    decode_cell(row, name, hint)
}

/// One column by position, for queries whose selected columns share a name.
pub(crate) fn cell_to_json_at(row: &Row, index: usize, hint: Option<&str>) -> serde_json::Value {
    decode_cell(row, index, hint)
}

fn decode_cell<'a>(
    row: &Row,
    column: impl Into<laravel::db::ColumnIndex<'a>> + Copy,
    hint: Option<&str>,
) -> serde_json::Value {
    let boolean_column = matches!(hint, Some("boolean" | "switch" | "checkbox" | "toggle"));
    if boolean_column && let Ok(Some(value)) = row.try_get::<Option<bool>>(column) {
        return value.into();
    }
    if let Ok(Some(value)) = row.try_get::<Option<i64>>(column) {
        return value.into();
    }
    if let Ok(Some(value)) = row.try_get::<Option<f64>>(column) {
        return value.into();
    }
    if let Ok(Some(value)) = row.try_get::<Option<bool>>(column) {
        return value.into();
    }
    if let Ok(Some(value)) = row.try_get::<Option<String>>(column) {
        return value.into();
    }
    if let Ok(Some(value)) = row.try_get::<Option<serde_json::Value>>(column) {
        return value;
    }
    serde_json::Value::Null
}

/// Read one record by primary key, decoded to JSON.
pub async fn find(
    connection: &Connection,
    resource: &Resource,
    id: i64,
) -> laravel::Result<Option<serde_json::Value>> {
    let rows: Vec<Row> = connection
        .table(resource.table.as_str())
        .filter(col("id").eq(id))
        .limit(1)
        .into_query()
        .select()
        .await?;
    Ok(rows.first().map(|row| record_to_json(row, resource)))
}

/// Read the row count of a resource's table, for navigation and diagnostics.
pub async fn count_rows(connection: &Connection, resource: &Resource) -> laravel::Result<u64> {
    connection.table(resource.table.as_str()).count().await
}

#[cfg(test)]
mod tests {
    use laravel::config::database::{ConnectionConfig, Database};
    use laravel::db::DatabaseManager;

    use super::*;

    fn resource() -> Resource {
        serde_yaml_ng::from_str(
            r#"
resource: todos
table: todos
label: Todos
list:
  perPage: 25
  defaultSort: { field: title, dir: desc }
  searchable: [title]
  columns:
    - { name: id, sortable: true }
    - { name: title, sortable: true, searchable: true }
    - { name: done, type: boolean }
  filters:
    - { name: done, type: checkbox }
    - { name: title, type: text }
    - { name: created_at, type: daterange }
    - name: state
      type: group
      filters:
        - { name: qty, type: number }
"#,
        )
        .unwrap()
    }

    async fn connection() -> Connection {
        let connection = DatabaseManager::new(&Database::default(), "/tmp")
            .connect(ConnectionConfig::new("sqlite::memory:"))
            .unwrap();
        connection
            .query(
                "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT, done BOOLEAN, qty INTEGER, created_at TEXT)",
            )
            .statement()
            .await
            .unwrap();
        for (id, title, done, qty, created_at) in [
            (1, "alpha", 0, 5, "2024-01-10"),
            (2, "beta", 1, 9, "2024-02-20"),
            (3, "gamma", 1, 9, "2024-03-30"),
        ] {
            connection
                .query(
                    "INSERT INTO todos (id, title, done, qty, created_at) VALUES (?, ?, ?, ?, ?)",
                )
                .bind(id)
                .bind(title)
                .bind(done)
                .bind(qty)
                .bind(created_at)
                .insert()
                .await
                .unwrap();
        }
        connection
    }

    #[test]
    fn caps_per_page_and_keeps_schema_defaults() {
        let resource = resource();
        let query = ListQuery::parse("perPage=10000&page=3", &resource, DEFAULT_PER_PAGE_CAP);
        assert_eq!(query.per_page, DEFAULT_PER_PAGE_CAP);
        assert_eq!(query.page, 3);
        assert_eq!(query.sort.as_deref(), Some("title"));
        assert_eq!(query.dir, "desc");

        let query = ListQuery::parse("perPage=7", &resource, 5);
        assert_eq!(query.per_page, 5, "custom cap wins");

        let query = ListQuery::parse("", &resource, DEFAULT_PER_PAGE_CAP);
        assert_eq!(query.per_page, 25, "schema perPage");
        let query = ListQuery::parse("page=0&perPage=0", &resource, DEFAULT_PER_PAGE_CAP);
        assert_eq!(query.page, 1);
        assert_eq!(query.per_page, 1);
    }

    #[test]
    fn whitelists_sort_and_filters() {
        let resource = resource();
        let query = ListQuery::parse(
            "sort=id&dir=DESC&filters[done]=1&filters[evil]=x&filters[qty]=9&filters[title][]=",
            &resource,
            DEFAULT_PER_PAGE_CAP,
        );
        assert_eq!(query.sort.as_deref(), Some("id"));
        assert_eq!(query.dir, "desc");
        assert_eq!(
            query.filters,
            BTreeMap::from([
                ("done".to_owned(), "1".to_owned()),
                ("qty".to_owned(), "9".to_owned())
            ])
        );

        let query = ListQuery::parse(
            "sort=password&search=%20hi%20",
            &resource,
            DEFAULT_PER_PAGE_CAP,
        );
        assert_eq!(
            query.sort.as_deref(),
            Some("title"),
            "unknown sort falls back to defaultSort"
        );
        assert_eq!(query.search.as_deref(), Some("hi"));
    }

    #[test]
    fn unsafe_schema_default_sort_is_dropped() {
        let mut resource = resource();
        resource.list.as_mut().unwrap().default_sort = Some(crate::schema::Sort {
            field: "password".into(),
            ..Default::default()
        });
        let query = ListQuery::parse("", &resource, DEFAULT_PER_PAGE_CAP);
        assert_eq!(query.sort, None);
    }

    #[test]
    fn searchable_fields_are_deduped_and_whitelisted() {
        let mut resource = resource();
        resource
            .list
            .as_mut()
            .unwrap()
            .searchable
            .push("title".into());
        resource
            .list
            .as_mut()
            .unwrap()
            .searchable
            .push("bad name".into());
        assert_eq!(searchable_fields(&resource), vec!["title".to_owned()]);
    }

    #[tokio::test]
    async fn paginates_filters_searches_and_sorts() {
        let connection = connection().await;
        let resource = resource();

        let query = ListQuery::parse("", &resource, DEFAULT_PER_PAGE_CAP);
        let records = paginate(&connection, &resource, &query).await.unwrap();
        assert_eq!(records.total, 3);
        assert_eq!(records.per_page, 25);
        assert_eq!(records.current_page, 1);
        assert_eq!(records.last_page, 1);
        assert_eq!(records.from, Some(1));
        assert_eq!(records.to, Some(3));
        assert_eq!(records.data[0]["title"], "gamma", "defaultSort desc");

        let query = ListQuery::parse(
            "filters[done]=1&perPage=1&page=2",
            &resource,
            DEFAULT_PER_PAGE_CAP,
        );
        let records = paginate(&connection, &resource, &query).await.unwrap();
        assert_eq!(records.total, 2);
        assert_eq!(records.last_page, 2);
        assert_eq!(records.current_page, 2);
        assert_eq!(records.from, Some(2));
        assert_eq!(records.to, Some(2));
        assert_eq!(records.data.len(), 1);

        let query = ListQuery::parse("search=bet", &resource, DEFAULT_PER_PAGE_CAP);
        let records = paginate(&connection, &resource, &query).await.unwrap();
        assert_eq!(records.total, 1);
        assert_eq!(records.data[0]["title"], "beta");

        let query = ListQuery::parse(
            "filters[created_at]=2024-02-01|2024-12-31",
            &resource,
            DEFAULT_PER_PAGE_CAP,
        );
        let records = paginate(&connection, &resource, &query).await.unwrap();
        assert_eq!(records.total, 2, "daterange between");

        let query = ListQuery::parse("search=' OR 1=1 --", &resource, DEFAULT_PER_PAGE_CAP);
        let records = paginate(&connection, &resource, &query).await.unwrap();
        assert_eq!(records.total, 0, "search value is bound, not inlined");
    }

    #[tokio::test]
    async fn decodes_rows_and_finds_by_id() {
        let connection = connection().await;
        let resource = resource();

        let record = find(&connection, &resource, 2).await.unwrap().unwrap();
        assert_eq!(record["id"], 2);
        assert_eq!(record["title"], "beta");
        assert_eq!(
            record["done"], true,
            "schema boolean hint decodes a boolean"
        );
        assert!(find(&connection, &resource, 99).await.unwrap().is_none());

        assert_eq!(count_rows(&connection, &resource).await.unwrap(), 3);
    }

    #[test]
    fn daterange_accepts_dots_and_trims() {
        assert_eq!(
            split_range(" 2024-01-01..2024-02-01 "),
            (Some("2024-01-01".to_owned()), Some("2024-02-01".to_owned()))
        );
        assert_eq!(split_range("|"), (None, None));
        assert_eq!(
            split_range("2024-01-01"),
            (Some("2024-01-01".to_owned()), None)
        );
    }
}
