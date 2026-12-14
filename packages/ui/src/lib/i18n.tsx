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
  "nav.noResources": "Нет ресурсов.",
  "repeater.empty": "Нет элементов.",
  "repeater.add": "Добавить",
  "bulk.deleteSelected": "Удалить выбранные ({count})",
  "bulk.confirmTitle": "Удалить выбранные записи?",
  "bulk.confirmBody": "Будут удалены {count} запис(ей). Действие необратимо.",
  "bulk.confirm": "Удалить",
  "list.export": "Экспорт CSV",
  "list.import": "Импорт CSV",
  "list.importFailed": "Не удалось импортировать файл",
  "filter.from": "с",
  "filter.to": "по",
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
  "filter.all": "Все",
  "relation.manage": "Управлять {relation}",
  "relation.manageLabel": "Управлять связями",
  "relation.empty": "Пусто.",
  "relation.pivotTitle": "Pivot-поля",
  "relation.editPivot": "Изменить pivot-поля",
  "relation.detach": "Отвязать",
  "relation.attach": "Привязать",
  "relation.record": "Запись",
  "relation.failed": "Не удалось обновить связи",
  "relation.namePlaceholder": "Название",
  "relation.selectPlaceholder": "Выберите…",
  "upload.error": "Ошибка загрузки",
  "upload.noPath": "Сервер не вернул путь к файлу",
  "upload.tooLarge": "{name}: превышает {max} КБ",
  "theme.toggle": "Переключить тему",
  "palette.title": "Командная палитра",
  "palette.description": "Быстрый переход по разделам",
  "palette.placeholder": "Поиск раздела…",
  "palette.noResults": "Ничего не найдено.",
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
  "nav.noResources": "No resources.",
  "repeater.empty": "No items.",
  "repeater.add": "Add",
  "bulk.deleteSelected": "Delete selected ({count})",
  "bulk.confirmTitle": "Delete selected records?",
  "bulk.confirmBody": "{count} record(s) will be deleted. This cannot be undone.",
  "bulk.confirm": "Delete",
  "list.export": "Export CSV",
  "list.import": "Import CSV",
  "list.importFailed": "Could not import the file",
  "filter.from": "from",
  "filter.to": "to",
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
  "filter.all": "All",
  "relation.manage": "Manage {relation}",
  "relation.manageLabel": "Manage relations",
  "relation.empty": "Empty.",
  "relation.pivotTitle": "Pivot fields",
  "relation.editPivot": "Edit pivot fields",
  "relation.detach": "Detach",
  "relation.attach": "Attach",
  "relation.record": "Record",
  "relation.failed": "Could not update relations",
  "relation.namePlaceholder": "Name",
  "relation.selectPlaceholder": "Choose…",
  "upload.error": "Upload failed",
  "upload.noPath": "The server did not return a file path",
  "upload.tooLarge": "{name}: exceeds {max} KB",
  "theme.toggle": "Toggle theme",
  "palette.title": "Command palette",
  "palette.description": "Quick navigation across sections",
  "palette.placeholder": "Search sections…",
  "palette.noResults": "No results found.",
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
 */
function resolveTemplate(key: string, dict: Record<string, string>, overrides?: TranslationOverrides): string {
  const canonical = ru[key as TranslationKey] ?? key;
  const value = dict[key] ?? canonical;
  return overrides?.[key] ?? overrides?.[canonical] ?? value;
}

/** Replace `{name}` placeholders in a single pass (param values may contain braces). */
function interpolate(template: string, params?: TranslationParams): string {
  if (!params) return template;
  return template.replace(/\{(\w+)\}/g, (match, name: string) =>
    params[name] == null ? match : String(params[name]),
  );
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
  const t = useCallback<TFunction>((key, params) => interpolate(resolveTemplate(key, dict, translations), params), [dict, translations]);
  return <I18nContext.Provider value={{ locale, dict, t }}>{children}</I18nContext.Provider>;
}

export function useT(): TFunction {
  return useContext(I18nContext).t;
}

export function useLocale(): string {
  return useContext(I18nContext).locale;
}
