package laravelgo

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CSV import/export for list views (opt-in via list.importable / list.exportable).
const (
	maxExportRows  = 10000
	maxImportRows  = 10000
	maxImportBytes = 10 << 20 // 10 MB
)

// ImportResult is the JSON response of a CSV import.
type ImportResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors,omitempty"`
}

// ResourceExport streams the current list selection (filters/search/sort) as CSV.
func (a *Adapter) ResourceExport(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	if res.List == nil || !res.List.Exportable {
		http.NotFound(w, r)
		return
	}
	q := ParseListQuery(r, res)
	q.Page = 1
	q.PerPage = maxExportRows

	var rows []map[string]any
	if a.Repo != nil {
		var err error
		rows, _, err = a.Repo.List(r.Context(), res, q)
		if err != nil {
			a.fail(w, r, http.StatusInternalServerError, "export error", err)
			return
		}
	}

	cols := exportColumns(res, rows)
	filename := fmt.Sprintf("%s-%s.csv", res.Resource, time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	// BOM keeps Excel from mangling UTF-8 (e.g. Cyrillic) values.
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	_ = cw.Write(cols)
	for _, row := range rows {
		record := make([]string, len(cols))
		for i, name := range cols {
			record[i] = csvValue(rowValue(row, name))
		}
		_ = cw.Write(record)
	}
	cw.Flush()
}

// ResourceImport reads a CSV file (multipart "file" or raw body), creates rows
// through the normal save pipeline and returns per-row counts.
func (a *Adapter) ResourceImport(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	if res.List == nil || !res.List.Importable {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	src, err := importSource(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ImportResult{Errors: []string{err.Error()}})
		return
	}
	defer src.Close()

	reader := csv.NewReader(src)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ImportResult{Errors: []string{"empty CSV: " + err.Error()}})
		return
	}
	allowed := importableFields(res)
	index := map[int]string{}
	for i, raw := range header {
		name := strings.TrimSpace(raw)
		if i == 0 {
			name = strings.TrimPrefix(name, "\uFEFF")
		}
		if allowed[name] {
			index[i] = name
		}
	}
	if len(index) == 0 {
		writeJSON(w, http.StatusBadRequest, ImportResult{Errors: []string{"no importable columns in CSV header"}})
		return
	}

	result := ImportResult{}
	for rowNum := 2; ; rowNum++ {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			result.Errors = appendLimited(result.Errors, fmt.Sprintf("row %d: %v", rowNum, err))
			break
		}
		if rowNum-1 > maxImportRows {
			result.Errors = appendLimited(result.Errors, fmt.Sprintf("row limit %d reached", maxImportRows))
			break
		}
		data := map[string]any{}
		for i, name := range index {
			if i < len(row) && row[i] != "" {
				data[name] = row[i]
			}
		}
		if len(data) == 0 {
			result.Skipped++
			continue
		}
		if errs := ValidateFormCreate(res.Form, data); len(errs) > 0 {
			result.Skipped++
			result.Errors = appendLimited(result.Errors, fmt.Sprintf("row %d: %s", rowNum, validationMessage(errs)))
			continue
		}
		if _, err := SaveForm(r.Context(), a.Repo, a.hooks(), res, data, SaveCreate, ""); err != nil {
			result.Skipped++
			result.Errors = appendLimited(result.Errors, fmt.Sprintf("row %d: %v", rowNum, err))
			continue
		}
		result.Imported++
	}
	writeJSON(w, http.StatusOK, result)
}

// importSource accepts a multipart upload ("file") or a raw CSV body.
func importSource(r *http.Request) (io.ReadCloser, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		file, _, err := r.FormFile("file")
		if err != nil {
			return nil, fmt.Errorf("file: %w", err)
		}
		return file, nil
	}
	return io.NopCloser(r.Body), nil
}

// exportColumns prefers declared visible list columns, then row keys.
func exportColumns(res *Resource, rows []map[string]any) []string {
	var cols []string
	seen := map[string]bool{}
	if res.List != nil {
		for _, c := range res.List.Columns {
			if c.Invisible || c.Name == "" || seen[c.Name] {
				continue
			}
			seen[c.Name] = true
			cols = append(cols, c.Name)
		}
	}
	if len(cols) == 0 && len(rows) > 0 {
		for k := range rows[0] {
			cols = append(cols, k)
		}
		sort.Strings(cols)
	}
	return cols
}

// importableFields is the CSV column whitelist. It mirrors the write path
// (SafeColumns) so imported values are not silently dropped by BuildInsert.
func importableFields(res *Resource) map[string]bool {
	return SafeColumns(res)
}

// rowValue resolves a dot-path against a record map.
func rowValue(row map[string]any, path string) any {
	var cur any = row
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[part]
	}
	return cur
}

// csvValue renders a cell value for CSV output, neutralizing spreadsheet
// formula injection (`=`, `+`, `@`, tab/CR prefixes; `-` only when non-numeric).
func csvValue(v any) string {
	var s string
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		s = x
	case bool:
		if x {
			s = "1"
		} else {
			s = "0"
		}
	case time.Time:
		s = x.Format(time.RFC3339)
	default:
		if b, err := json.Marshal(x); err == nil && (strings.HasPrefix(string(b), "{") || strings.HasPrefix(string(b), "[")) {
			s = string(b)
		} else {
			s = fmt.Sprint(x)
		}
	}
	return csvSafe(s)
}

func csvSafe(s string) string {
	if s == "" {
		return s
	}
	// Excel/Sheets ignore leading whitespace and BOM before a formula, so
	// probe the first meaningful character but prefix the original value.
	if s[0] == '\t' || s[0] == '\r' {
		return "'" + s
	}
	probe := strings.TrimLeft(s, " \t\r\n\uFEFF\u0000")
	if probe == "" {
		return s
	}
	switch probe[0] {
	case '=', '+', '@', '|', '%':
		return "'" + s
	case '-':
		if _, err := strconv.ParseFloat(strings.TrimSpace(probe), 64); err != nil {
			return "'" + s
		}
	}
	return s
}

func validationMessage(errs map[string][]string) string {
	keys := make([]string, 0, len(errs))
	for k := range errs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+strings.Join(errs[k], ", "))
	}
	return strings.Join(parts, "; ")
}

func appendLimited(list []string, item string) []string {
	const limit = 20
	if len(list) >= limit {
		return list
	}
	return append(list, item)
}
