package laravelgo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// Record reordering (RISK_REGISTER R38), the Quaestor version of October's
// ReorderController behavior for the `Sortable` trait.
//
// A resource opts in with `list.reorder: true` (and optionally
// `list.reorderColumn`, default sort_order). The UI then renders up/down
// controls on the list and posts to `POST {BaseURL}/{resource}/reorder`.
//
// Accepted bodies (JSON object or url-encoded form):
//   - {"ids": [...]}                        new order of the records shown; their
//     current sort values are permuted (October's setSortableOrder semantics,
//     computed server-side), so records on other pages keep their values;
//   - {"record_ids": [...], "sort_orders": [...]}  October's october.reorder.js
//     wire format: each record is written the posted sort value;
//   - {"id": 7, "position": 3}              move one record to the absolute
//     1-based rank in the reorder column order.
//
// `ids` wins when several forms are present. The response is JSON
// `{"ok":true,"ids":[...]}` (the resulting order) or an Inertia redirect back
// to the list.

// DefaultReorderColumn is the sort column used when a resource enables
// reordering without naming one - October's Sortable trait default.
const DefaultReorderColumn = "sort_order"

// Reorder errors. The HTTP mapping lives in reorderErrorStatus.
var (
	// errReorderInvalid reports a malformed request: wrong shape, duplicate
	// ids, a length mismatch or an out-of-range position (400).
	errReorderInvalid = errors.New("invalid reorder request")
	// errReorderNotFound reports an id that does not exist in the resource
	// table (404).
	errReorderNotFound = errors.New("reorder record not found")
	// errReorderUnsupported reports a repository without the reorder
	// capability or without transactions (501).
	errReorderUnsupported = errors.New("repository does not support reordering")
)

// SortOrderEntry is one record's id and current sort value. Valid is false
// when the column is NULL or not an integer.
type SortOrderEntry struct {
	ID    string
	Order int64
	Valid bool
}

// SortOrderUpdate is one sort value to write.
type SortOrderUpdate struct {
	ID    string
	Order int64
}

// ReorderRepository is the optional persistence capability behind list
// reordering. SQLRepository implements it; a repository without it makes the
// endpoint answer 501.
type ReorderRepository interface {
	// SortOrderEntries returns every record of the resource ordered by the
	// sort column (ties by id), with the current sort value.
	SortOrderEntries(ctx context.Context, res *Resource, column string) ([]SortOrderEntry, error)
	// SetSortOrders writes the given sort values; the caller wraps it in a
	// transaction.
	SetSortOrders(ctx context.Context, res *Resource, column string, updates []SortOrderUpdate) error
}

// reorderEnabled reports whether the resource opted into list reordering.
func (res *Resource) reorderEnabled() bool {
	return res != nil && res.List != nil && res.List.Reorder
}

// reorderColumn returns the configured sort column or the default.
func (res *Resource) reorderColumn() string {
	if res != nil && res.List != nil && res.List.ReorderColumn != "" {
		return res.List.ReorderColumn
	}
	return DefaultReorderColumn
}

// reorderResponse is the JSON envelope of the endpoint.
type reorderResponse struct {
	OK    bool     `json:"ok"`
	IDs   []string `json:"ids,omitempty"`
	Error string   `json:"error,omitempty"`
}

// ResourceReorder handles POST {BaseURL}/{resource}/reorder: it validates the
// requested order against the resource's records and persists the new sort
// values in one transaction.
func (a *Adapter) ResourceReorder(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	if !res.reorderEnabled() {
		a.writeReorderError(w, r, http.StatusBadRequest, "reorder is not enabled for this resource", nil)
		return
	}
	column := res.reorderColumn()
	if !IsValidIdentifier(column) {
		a.writeReorderError(w, r, http.StatusInternalServerError, "invalid reorder column", nil)
		return
	}
	body, err := readBodyData(r)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		a.writeReorderError(w, r, status, "invalid request body", err)
		return
	}
	req, err := parseReorderRequest(body)
	if err != nil {
		a.writeReorderError(w, r, reorderErrorStatus(err), err.Error(), err)
		return
	}
	if _, ok := a.Repo.(ReorderRepository); !ok {
		a.writeReorderError(w, r, http.StatusNotImplemented, "repository does not support reordering", errReorderUnsupported)
		return
	}
	tr, ok := a.Repo.(TransactionalRepository)
	if !ok {
		a.writeReorderError(w, r, http.StatusNotImplemented, "repository does not support transactions", errReorderUnsupported)
		return
	}
	if err := a.checkReorderColumn(r.Context(), res, column); err != nil {
		a.writeReorderError(w, r, http.StatusInternalServerError, "reorder column is not available", err)
		return
	}
	var resultIDs []string
	err = tr.InTransaction(r.Context(), func(tx Repository) error {
		rr, ok := tx.(ReorderRepository)
		if !ok {
			return errReorderUnsupported
		}
		// The read runs inside the transaction that writes: the values cannot
		// change between planning and saving, and the repository locks the
		// rows where the dialect supports it (see sortOrderQuery).
		entries, err := rr.SortOrderEntries(r.Context(), res, column)
		if err != nil {
			return fmt.Errorf("reorder read: %w", err)
		}
		updates, ids, err := planReorder(req, entries)
		if err != nil {
			return err
		}
		resultIDs = ids
		return rr.SetSortOrders(r.Context(), res, column, updates)
	})
	if err != nil {
		status := http.StatusInternalServerError
		msg := "reorder failed"
		switch {
		case errors.Is(err, errReorderUnsupported):
			status, msg = http.StatusNotImplemented, "repository does not support reordering"
		case errors.Is(err, errReorderInvalid), errors.Is(err, errReorderNotFound):
			status, msg = reorderErrorStatus(err), err.Error()
		}
		a.writeReorderError(w, r, status, msg, err)
		return
	}
	a.writeReorderOK(w, r, res, resultIDs)
}

// checkReorderColumn verifies the sort column is a real column when the
// repository can answer (SQLRepository implements ColumnChecker). The schema
// loader has no database access, so the check runs on the request instead of
// at load time; a repository without the capability leaves the schema trusted.
func (a *Adapter) checkReorderColumn(ctx context.Context, res *Resource, column string) error {
	cc, ok := a.Repo.(ColumnChecker)
	if !ok {
		return nil
	}
	has, err := cc.HasColumn(ctx, res.Table, column)
	if err != nil {
		return err
	}
	if !has {
		return fmt.Errorf("reorder column %q does not exist in table %q", column, res.Table)
	}
	return nil
}

// planReorder turns one parsed request into the sort writes and the resulting
// id order, against the entries read inside the transaction.
func planReorder(req reorderRequest, entries []SortOrderEntry) ([]SortOrderUpdate, []string, error) {
	var updates []SortOrderUpdate
	var ids []string
	var err error
	switch req.kind {
	case reorderByIDs:
		updates, err = reorderPlanIDs(entries, req.ids)
		ids = req.ids
	case reorderByPosition:
		updates, err = reorderPlanPosition(entries, req.movedID, req.position)
		for _, u := range updates {
			ids = append(ids, u.ID)
		}
	case reorderByOctober:
		updates, err = reorderPlanOctober(entries, req.ids, req.orders)
		ids = req.ids
	default:
		return nil, nil, fmt.Errorf("%w: unknown reorder form", errReorderInvalid)
	}
	if err != nil {
		return nil, nil, err
	}
	return updates, ids, nil
}

// reorderErrorStatus maps a planning error to its HTTP status.
func reorderErrorStatus(err error) int {
	switch {
	case errors.Is(err, errReorderNotFound):
		return http.StatusNotFound
	case errors.Is(err, errReorderUnsupported):
		return http.StatusNotImplemented
	default:
		return http.StatusBadRequest
	}
}

// writeReorderOK answers the successful request: an Inertia request is
// redirected back to the list (with a flash), anything else gets the JSON
// envelope with the resulting order.
func (a *Adapter) writeReorderOK(w http.ResponseWriter, r *http.Request, res *Resource, ids []string) {
	if IsInertia(r) {
		SetFlash(w, "success", a.localized("Порядок сохранён.", "Order saved."))
		Redirect(w, r, a.baseURL()+"/"+res.Resource)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(reorderResponse{OK: true, IDs: ids})
}

// writeReorderError logs the failure and answers a JSON error body (the
// counterpart of writeActionError). The underlying error text is only exposed
// in local/development.
func (a *Adapter) writeReorderError(w http.ResponseWriter, r *http.Request, status int, msg string, err error) {
	attrs := []any{"error", err, "status", status, "method", r.Method, "path", r.URL.Path}
	if res := r.PathValue("resource"); res != "" {
		attrs = append(attrs, "resource", res)
	}
	if status >= http.StatusInternalServerError {
		a.logger().Error(msg, attrs...)
	} else {
		a.logger().Warn(msg, attrs...)
	}
	detail := msg
	if a.devMode() && err != nil {
		detail += ": " + err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(reorderResponse{OK: false, Error: detail})
}

// reorderKind is the parsed body form.
type reorderKind int

const (
	reorderByIDs reorderKind = iota
	reorderByPosition
	reorderByOctober
)

// reorderRequest is one parsed reorder payload.
type reorderRequest struct {
	kind     reorderKind
	ids      []string // id-sequence and October forms
	orders   []int64  // October form, parallel to ids
	movedID  string   // position form
	position int      // position form, 1-based
}

// bodyField reads a body key in both plain and PHP-style array form, so a
// url-encoded jQuery post (`ids[]=1&ids[]=2`) works like the JSON one.
func bodyField(body map[string]any, name string) (any, bool) {
	if raw, ok := body[name]; ok && raw != nil {
		return raw, true
	}
	if raw, ok := body[name+"[]"]; ok && raw != nil {
		return raw, true
	}
	return nil, false
}

// parseReorderRequest reads the body form by precedence: ids, then
// record_ids+sort_orders, then id+position.
func parseReorderRequest(body map[string]any) (reorderRequest, error) {
	if raw, ok := bodyField(body, "ids"); ok {
		ids, err := reorderStringList(raw)
		if err != nil {
			return reorderRequest{}, err
		}
		return reorderRequest{kind: reorderByIDs, ids: ids}, nil
	}
	if rawIDs, ok := bodyField(body, "record_ids"); ok {
		ids, err := reorderStringList(rawIDs)
		if err != nil {
			return reorderRequest{}, err
		}
		rawOrders, ok := bodyField(body, "sort_orders")
		if !ok {
			return reorderRequest{}, fmt.Errorf("%w: record_ids requires sort_orders", errReorderInvalid)
		}
		orders, err := reorderIntList(rawOrders)
		if err != nil {
			return reorderRequest{}, err
		}
		if len(ids) != len(orders) {
			return reorderRequest{}, fmt.Errorf("%w: record_ids and sort_orders length mismatch", errReorderInvalid)
		}
		return reorderRequest{kind: reorderByOctober, ids: ids, orders: orders}, nil
	}
	if rawID, ok := body["id"]; ok && rawID != nil {
		rawPos, ok := body["position"]
		if !ok {
			return reorderRequest{}, fmt.Errorf("%w: id requires position", errReorderInvalid)
		}
		pos, ok := reorderInt64(rawPos)
		if !ok {
			return reorderRequest{}, fmt.Errorf("%w: position must be an integer", errReorderInvalid)
		}
		id, ok := reorderID(rawID)
		if !ok {
			return reorderRequest{}, fmt.Errorf("%w: id must be a string or an integer", errReorderInvalid)
		}
		return reorderRequest{kind: reorderByPosition, movedID: id, position: int(pos)}, nil
	}
	return reorderRequest{}, fmt.Errorf("%w: expected ids, record_ids+sort_orders or id+position", errReorderInvalid)
}

// reorderStringList normalizes an id list from JSON ([]any) or a form body.
func reorderStringList(raw any) ([]string, error) {
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case []string:
		items = make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
	default:
		return nil, fmt.Errorf("%w: ids must be a list", errReorderInvalid)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: ids must not be empty", errReorderInvalid)
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		id, ok := reorderID(item)
		if !ok {
			return nil, fmt.Errorf("%w: invalid id %v", errReorderInvalid, item)
		}
		if seen[id] {
			return nil, fmt.Errorf("%w: duplicate id %q", errReorderInvalid, id)
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

// reorderID converts one id from a JSON or form list: a non-empty string or an
// integral number. Anything else (a bool, an object, a fractional number) is
// not an id - stringifying it would silently address another record
// (true would become "1").
func reorderID(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, x != ""
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return "", false
		}
		return strconv.FormatInt(n, 10), true
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) && x == math.Trunc(x) && math.Abs(x) <= 9.007199254740992e15 {
			return strconv.FormatInt(int64(x), 10), true
		}
	case int:
		return strconv.Itoa(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	}
	return "", false
}

// reorderIntList normalizes a sort-order list.
func reorderIntList(raw any) ([]int64, error) {
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case []string:
		items = make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
	default:
		return nil, fmt.Errorf("%w: sort_orders must be a list", errReorderInvalid)
	}
	out := make([]int64, 0, len(items))
	for _, item := range items {
		n, ok := reorderInt64(item)
		if !ok {
			return nil, fmt.Errorf("%w: sort order %v is not an integer", errReorderInvalid, item)
		}
		out = append(out, n)
	}
	return out, nil
}

// reorderInt64 converts a JSON number (float64), a Go integer or a numeric
// string to int64. Integral floats within the exact-integer range only.
func reorderInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) && x == math.Trunc(x) && math.Abs(x) <= 9.007199254740992e15 {
			return int64(x), true
		}
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return n, true
		}
	}
	return 0, false
}

// reorderPlanIDs computes the writes for the id-sequence form. The requested
// order receives the records' current sort values (multiset preserved), so a
// swap only swaps two values and records on other pages keep theirs - the
// same result October's setSortableOrder produces from record_ids +
// sort_orders. When the values are not distinct (duplicates or NULL), the
// sequence is numbered from the smallest current value instead: permuting
// equal values would be a no-op.
func reorderPlanIDs(entries []SortOrderEntry, ids []string) ([]SortOrderUpdate, error) {
	known := make(map[string]bool, len(entries))
	for _, e := range entries {
		known[e.ID] = true
	}
	targets := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !known[id] {
			return nil, fmt.Errorf("%w: id %q", errReorderNotFound, id)
		}
		targets[id] = true
	}
	return assignSortOrders(entries, targets, ids), nil
}

// reorderPlanPosition computes the writes for the position form: the record is
// moved to the 1-based rank position among every record, then the existing
// sort values are reassigned to the new sequence.
func reorderPlanPosition(entries []SortOrderEntry, id string, position int) ([]SortOrderUpdate, error) {
	n := len(entries)
	if position < 1 || position > n {
		return nil, fmt.Errorf("%w: position %d out of range 1..%d", errReorderInvalid, position, n)
	}
	idx := -1
	for i, e := range entries {
		if e.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("%w: id %q", errReorderNotFound, id)
	}
	seq := make([]string, 0, n)
	for i, e := range entries {
		if i != idx {
			seq = append(seq, e.ID)
		}
	}
	// Insert the moved id at its 1-based rank; seq now has n-1 elements.
	target := position - 1
	seq = append(seq, "")
	copy(seq[target+1:], seq[target:])
	seq[target] = id
	targets := make(map[string]bool, n)
	for _, e := range entries {
		targets[e.ID] = true
	}
	return assignSortOrders(entries, targets, seq), nil
}

// reorderPlanOctober computes the writes for October's wire form: the posted
// sort values are written as-is (the client owns them, like setSortableOrder).
func reorderPlanOctober(entries []SortOrderEntry, ids []string, orders []int64) ([]SortOrderUpdate, error) {
	known := make(map[string]bool, len(entries))
	for _, e := range entries {
		known[e.ID] = true
	}
	updates := make([]SortOrderUpdate, 0, len(ids))
	for i, id := range ids {
		if !known[id] {
			return nil, fmt.Errorf("%w: id %q", errReorderNotFound, id)
		}
		updates = append(updates, SortOrderUpdate{ID: id, Order: orders[i]})
	}
	return updates, nil
}

// assignSortOrders distributes the current sort values of the target records
// over seq. When those values are distinct they are simply permuted: a move
// swaps values instead of renumbering the page, so records on other pages keep
// theirs. When they are not distinct (duplicates or NULL - a never-initialized
// column), permuting equal values would be a no-op, so the whole table is
// renumbered along the desired global order instead (renumberSortOrders):
// numbering from the smallest value would collide with untouched records of
// other pages and let a page flood the ones before it.
func assignSortOrders(entries []SortOrderEntry, targets map[string]bool, seq []string) []SortOrderUpdate {
	var values []int64
	allValid := true
	for _, e := range entries {
		if !targets[e.ID] {
			continue
		}
		if e.Valid {
			values = append(values, e.Order)
		} else {
			allValid = false
		}
	}
	if allValid && len(values) == len(seq) && allDistinct(values) {
		updates := make([]SortOrderUpdate, 0, len(seq))
		for i, id := range seq {
			updates = append(updates, SortOrderUpdate{ID: id, Order: values[i]})
		}
		return updates
	}
	return renumberSortOrders(entries, targets, seq)
}

// renumberSortOrders assigns consecutive values to the whole table in the
// desired global order: the entries order with the target records replaced by
// seq in place. Records outside the request keep their relative order, and
// only values that actually change are written. One reorder normalizes a
// duplicated/NULL column; every later move then takes the permutation path.
func renumberSortOrders(entries []SortOrderEntry, targets map[string]bool, seq []string) []SortOrderUpdate {
	desired := make([]string, 0, len(entries))
	next := 0
	for _, e := range entries {
		if targets[e.ID] && next < len(seq) {
			desired = append(desired, seq[next])
			next++
			continue
		}
		desired = append(desired, e.ID)
	}
	current := make(map[string]SortOrderEntry, len(entries))
	for _, e := range entries {
		current[e.ID] = e
	}
	updates := make([]SortOrderUpdate, 0, len(entries))
	for i, id := range desired {
		order := int64(i)
		if cur, ok := current[id]; ok && cur.Valid && cur.Order == order {
			continue
		}
		updates = append(updates, SortOrderUpdate{ID: id, Order: order})
	}
	return updates
}

func allDistinct(values []int64) bool {
	seen := make(map[int64]bool, len(values))
	for _, v := range values {
		if seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
