/**
 * Minimal i18n layer. Backends may send `locale` + flat `translations`
 * overrides in Inertia shared props; default is Russian and every built-in
 * component falls back to it, so existing UI text stays stable.
 */
import { createContext, useCallback, useContext, useMemo, type ReactNode } from "react";

export const ru = {
  "common.create": "Создать",
  "common.save": "Сохранить",
  "common.saving": "Сохранение…",
  "common.cancel": "Отмена",
  "common.search": "Найти",
  "common.searchPlaceholder": "Поиск…",
  "common.choose": "Выберите…",
  "common.name": "Название",
  "common.remove": "Удалить",
  "common.prev": "Назад",
  "common.next": "Вперёд",
  "common.uploading": "Загрузка…",
  "common.chooseFile": "Выбрать файл",
  "common.perPage": "На странице",
  "common.perPageAria": "Записей на странице",
  "common.selectAll": "Выбрать все",
  "common.selectRow": "Выбрать строку",
  "common.noRecords": "Нет данных.",
  "common.range": "{from}–{to} из {total}",
  "common.page": "{page} / {lastPage}",
  "common.moveUp": "Вверх",
  "common.moveDown": "Вниз",
  "common.removeRow": "Удалить строку",
  "common.chooseDate": "Выберите дату",
  "common.tagPlaceholder": "Тег…",
  "common.selectedCount": "{count} выбрано",
  "common.yes": "Да",
  "common.no": "Нет",
  "common.notFound": "Ничего не найдено.",
  "action.failed": "Не удалось выполнить действие",
  "action.forbidden": "Недостаточно прав для этого действия",
  "action.notFound": "Обработчик действия не найден",
  "action.noRecord": "Действие доступно только на странице сохранённой записи",
  "nav.noResources": "Нет ресурсов.",
  "nav.primary": "Основная навигация",
  "nav.site": "Навигация по сайту",
  "nav.group": "Группа навигации",
  "nav.open": "Открыть навигацию",
  "nav.expand": "Развернуть {label}",
  "nav.collapse": "Свернуть {label}",
  "breadcrumb.label": "Навигационная цепочка",
  "breadcrumb.more": "Ещё",
  "repeater.empty": "Нет элементов.",
  "repeater.add": "Добавить",
  "bulk.deleteSelected": "Удалить выбранные ({count})",
  "bulk.confirmTitle": "Удалить выбранные записи?",
  "bulk.confirmBody": "Будут удалены {count} запис(ей). Действие необратимо.",
  "bulk.confirm": "Удалить",
  "bulk.deleteFailed": "Не удалось удалить записи",
  "list.export": "Экспорт CSV",
  "list.import": "Импорт CSV",
  "list.importFailed": "Не удалось импортировать файл",
  "filter.from": "с",
  "filter.to": "по",
  "filter.applying": "Применение…",
  "editor.bold": "Полужирный",
  "editor.italic": "Курсив",
  "editor.strike": "Зачёркнутый",
  "editor.bulletList": "Маркированный список",
  "editor.orderedList": "Нумерованный список",
  "editor.blockquote": "Цитата",
  "editor.codeBlock": "Блок кода",
  "editor.undo": "Отменить",
  "editor.redo": "Повторить",
  "form.createTitle": "Создание",
  "form.editTitle": "Редактирование",
  "form.newTitle": "Новый {resource}",
  "form.editHeading": "Редактирование: {resource}",
  "form.unsavedChanges": "Есть несохранённые изменения. Уйти со страницы?",
  "form.errorSummary": "Не удалось сохранить форму",
  "form.unknownWidget": "Неизвестный виджет: {type}",
  "filter.all": "Все",
  "relation.manage": "Управлять {relation}",
  "relation.manageLabel": "Управлять связями",
  "relation.empty": "Пусто.",
  "relation.pivotTitle": "Pivot-поля",
  "relation.editPivot": "Изменить pivot-поля",
  "relation.detach": "Отвязать",
  "relation.detachDescription": "Запись будет отвязана, но не удалена.",
  "relation.attach": "Привязать",
  "relation.record": "Запись",
  "relation.failed": "Не удалось обновить связи",
  "relation.deleteDescription": "Связанная запись будет удалена безвозвратно.",
  "relation.namePlaceholder": "Название",
  "relation.selectPlaceholder": "Выберите…",
  "relation.searchAvailable": "Поиск по доступным",
  "relation.available": "Доступные",
  "relation.attached": "Привязанные",
  "relation.prevPage": "Предыдущая страница",
  "relation.nextPage": "Следующая страница",
  "relation.page": "Страница {page}",
  "upload.error": "Ошибка загрузки",
  "upload.noPath": "Сервер не вернул путь к файлу",
  "upload.tooLarge": "{name}: превышает {max} КБ",
  "theme.toggle": "Переключить тему",
  "palette.title": "Командная палитра",
  "palette.description": "Быстрый переход по разделам",
  "palette.placeholder": "Поиск раздела…",
  "palette.noResults": "Ничего не найдено.",
  "validation.required": "{label} обязательно.",
  "validation.string": "{label} должно быть строкой.",
  "validation.numeric": "{label} должно быть числом.",
  "validation.integer": "{label} должно быть целым числом.",
  "validation.boolean": "{label} должно быть булевым.",
  "validation.array": "{label} должно быть массивом.",
  "validation.email": "{label} должно быть корректным email.",
  "validation.url": "{label} должно быть корректным URL.",
  "validation.date": "{label} должно быть корректной датой.",
  "validation.max": "{label} не должно превышать {max}.",
  "validation.min": "{label} должно быть не менее {min}.",
  "validation.between": "{label} должно быть между {min} и {max}.",
  "validation.size": "{label} должно иметь размер {size}.",
  "validation.in": "{label} содержит недопустимое значение.",
  "validation.notIn": "{label} содержит недопустимое значение.",
  "validation.regex": "{label} не соответствует формату.",
  "validation.notRegex": "{label} не соответствует формату.",
  "validation.repeaterMin": "{label}: минимум {min} элементов.",
  "validation.repeaterMax": "{label}: максимум {max} элементов.",
} as const;

export const en: Record<TranslationKey, string> = {
  "common.create": "Create",
  "common.save": "Save",
  "common.saving": "Saving…",
  "common.cancel": "Cancel",
  "common.search": "Search",
  "common.searchPlaceholder": "Search…",
  "common.choose": "Choose…",
  "common.name": "Name",
  "common.remove": "Remove",
  "common.prev": "Previous",
  "common.next": "Next",
  "common.uploading": "Uploading…",
  "common.chooseFile": "Choose file",
  "common.perPage": "Per page",
  "common.perPageAria": "Records per page",
  "common.selectAll": "Select all",
  "common.selectRow": "Select row",
  "common.noRecords": "No data.",
  "common.range": "{from}–{to} of {total}",
  "common.page": "{page} / {lastPage}",
  "common.moveUp": "Move up",
  "common.moveDown": "Move down",
  "common.removeRow": "Remove row",
  "common.chooseDate": "Choose a date",
  "common.tagPlaceholder": "Tag…",
  "common.selectedCount": "{count} selected",
  "common.yes": "Yes",
  "common.no": "No",
  "common.notFound": "Nothing found.",
  "action.failed": "The action failed",
  "action.forbidden": "You do not have permission for this action",
  "action.notFound": "Action handler not found",
  "action.noRecord": "This action is only available on a saved record",
  "nav.noResources": "No resources.",
  "nav.primary": "Primary navigation",
  "nav.site": "Site navigation",
  "nav.group": "Navigation group",
  "nav.open": "Open navigation",
  "nav.expand": "Expand {label}",
  "nav.collapse": "Collapse {label}",
  "breadcrumb.label": "Breadcrumb",
  "breadcrumb.more": "More",
  "repeater.empty": "No items.",
  "repeater.add": "Add",
  "bulk.deleteSelected": "Delete selected ({count})",
  "bulk.confirmTitle": "Delete selected records?",
  "bulk.confirmBody": "{count} record(s) will be deleted. This cannot be undone.",
  "bulk.confirm": "Delete",
  "bulk.deleteFailed": "Could not delete the selected records",
  "list.export": "Export CSV",
  "list.import": "Import CSV",
  "list.importFailed": "Could not import the file",
  "filter.from": "from",
  "filter.to": "to",
  "filter.applying": "Applying…",
  "editor.bold": "Bold",
  "editor.italic": "Italic",
  "editor.strike": "Strikethrough",
  "editor.bulletList": "Bullet list",
  "editor.orderedList": "Ordered list",
  "editor.blockquote": "Blockquote",
  "editor.codeBlock": "Code block",
  "editor.undo": "Undo",
  "editor.redo": "Redo",
  "form.createTitle": "Create",
  "form.editTitle": "Edit",
  "form.newTitle": "New {resource}",
  "form.editHeading": "Edit: {resource}",
  "form.unsavedChanges": "You have unsaved changes. Leave the page?",
  "form.errorSummary": "Could not save the form",
  "form.unknownWidget": "Unknown widget: {type}",
  "filter.all": "All",
  "relation.manage": "Manage {relation}",
  "relation.manageLabel": "Manage relations",
  "relation.empty": "Empty.",
  "relation.pivotTitle": "Pivot fields",
  "relation.editPivot": "Edit pivot fields",
  "relation.detach": "Detach",
  "relation.detachDescription": "The record will be detached, not deleted.",
  "relation.attach": "Attach",
  "relation.record": "Record",
  "relation.failed": "Could not update relations",
  "relation.deleteDescription": "The related record will be permanently deleted.",
  "relation.namePlaceholder": "Name",
  "relation.selectPlaceholder": "Choose…",
  "relation.searchAvailable": "Search available",
  "relation.available": "Available",
  "relation.attached": "Attached",
  "relation.prevPage": "Previous page",
  "relation.nextPage": "Next page",
  "relation.page": "Page {page}",
  "upload.error": "Upload failed",
  "upload.noPath": "The server did not return a file path",
  "upload.tooLarge": "{name}: exceeds {max} KB",
  "theme.toggle": "Toggle theme",
  "palette.title": "Command palette",
  "palette.description": "Quick navigation across sections",
  "palette.placeholder": "Search sections…",
  "palette.noResults": "No results found.",
  "validation.required": "{label} is required.",
  "validation.string": "{label} must be a string.",
  "validation.numeric": "{label} must be a number.",
  "validation.integer": "{label} must be an integer.",
  "validation.boolean": "{label} must be a boolean.",
  "validation.array": "{label} must be an array.",
  "validation.email": "{label} must be a valid email address.",
  "validation.url": "{label} must be a valid URL.",
  "validation.date": "{label} must be a valid date.",
  "validation.max": "{label} must not exceed {max}.",
  "validation.min": "{label} must be at least {min}.",
  "validation.between": "{label} must be between {min} and {max}.",
  "validation.size": "{label} must be exactly {size}.",
  "validation.in": "{label} contains an invalid value.",
  "validation.notIn": "{label} contains an invalid value.",
  "validation.regex": "{label} has an invalid format.",
  "validation.notRegex": "{label} has an invalid format.",
  "validation.repeaterMin": "{label}: at least {min} item(s).",
  "validation.repeaterMax": "{label}: at most {max} item(s).",
};

export type TranslationKey = keyof typeof ru;
export type TranslationParams = Record<string, string | number>;
export type TranslationOverrides = Record<string, string>;

export function localeDictionary(locale = "ru"): Record<string, string> {
  return locale.toLowerCase().startsWith("en") ? en : ru;
}

/**
 * Resolve a key against a dictionary, then apply overrides. Overrides may
 * target the key or the canonical Russian source text (stable across locales).
 *
 * Prefer overriding by key. A text override matches EVERY key whose canonical
 * Russian text is identical: "Удалить" is shared by `common.remove` and
 * `bulk.confirm`, so `{ "Удалить": "…" }` replaces both at once.
 */
function resolveTemplate(key: string, dict: Record<string, string>, overrides?: TranslationOverrides): string {
  const canonical = ru[key as TranslationKey] ?? key;
  const value = dict[key] ?? canonical;
  return overrides?.[key] ?? overrides?.[canonical] ?? value;
}

/** Replace `{name}` placeholders in a single pass (param values may contain braces). */
function interpolate(template: string, params?: TranslationParams): string {
  if (!params) return template;
  return template.replace(/\{(\w+)\}/g, (match, name: string) => (params[name] == null ? match : String(params[name])));
}

/** Translate outside React (also used as the provider fallback). */
export function translate(
  key: string,
  params?: TranslationParams,
  overrides?: TranslationOverrides,
  locale = "ru",
): string {
  return interpolate(resolveTemplate(key, localeDictionary(locale), overrides), params);
}

export type TFunction = (key: string, params?: TranslationParams) => string;

interface I18nValue {
  locale: string;
  dict: Record<string, string>;
  t: TFunction;
}

const I18nContext = createContext<I18nValue>({
  locale: "ru",
  dict: ru,
  t: (key, params) => translate(key, params),
});

export function I18nProvider({
  locale = "ru",
  translations,
  children,
}: {
  locale?: string;
  translations?: TranslationOverrides;
  children: ReactNode;
}) {
  const dict = useMemo(() => localeDictionary(locale), [locale]);
  const t = useCallback<TFunction>(
    (key, params) => interpolate(resolveTemplate(key, dict, translations), params),
    [dict, translations],
  );
  return <I18nContext.Provider value={{ locale, dict, t }}>{children}</I18nContext.Provider>;
}

export function useT(): TFunction {
  return useContext(I18nContext).t;
}

export function useLocale(): string {
  return useContext(I18nContext).locale;
}
