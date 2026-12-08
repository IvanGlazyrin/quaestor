package laravelgo

import (
	"context"
	"fmt"
)

// RelationContext identifies one RelationManager instance for an owner record.
type RelationContext struct {
	Manager *RelationManager
	Owner   *Resource
	OwnerID string
	// Related is the related resource schema when Manager.Resource resolves;
	// used to whitelist create/update payloads.
	Related *Resource
}

// RelationRepository manages related records for RelationManager.
// ISP: an optional capability; Repository does not include it, so fakes stay small.
type RelationRepository interface {
	Related(ctx context.Context, rc RelationContext) ([]map[string]any, error)
	Available(ctx context.Context, rc RelationContext) ([]Option, error)
	Attach(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error
	Detach(ctx context.Context, rc RelationContext, relatedID string) error
	Sync(ctx context.Context, rc RelationContext, relatedIDs []string, pivot map[string]map[string]any) error
	CreateRelated(ctx context.Context, rc RelationContext, data map[string]any) (any, error)
	UpdateRelated(ctx context.Context, rc RelationContext, relatedID string, data map[string]any) error
	DeleteRelated(ctx context.Context, rc RelationContext, relatedID string) error
}

func (rc RelationContext) validate() error {
	m := rc.Manager
	if m == nil || rc.Owner == nil {
		return fmt.Errorf("relation: missing context")
	}
	if !IsValidIdentifier(m.RelatedTable) {
		return fmt.Errorf("relation: invalid relatedTable %q", m.RelatedTable)
	}
	if isPivotKind(m.Kind) {
		if !IsValidIdentifier(m.PivotTable) || !IsValidIdentifier(m.PivotForeignKey) || !IsValidIdentifier(m.PivotRelatedKey) {
			return fmt.Errorf("relation: invalid pivot identifiers")
		}
	} else if !IsValidIdentifier(m.ForeignKey) {
		return fmt.Errorf("relation: invalid foreignKey %q", m.ForeignKey)
	}
	if isMorphKind(m.Kind) && !IsValidIdentifier(m.MorphName) {
		return fmt.Errorf("relation: invalid morphName %q", m.MorphName)
	}
	return nil
}

func isPivotKind(kind string) bool { return kind == "belongsToMany" || kind == "morphToMany" }

func isMorphKind(kind string) bool { return kind == "morphMany" || kind == "morphToMany" }

func (m *RelationManager) relatedKey() string {
	if IsValidIdentifier(m.ValueField) {
		return m.ValueField
	}
	return "id"
}

func (m *RelationManager) relatedLabel() string {
	if IsValidIdentifier(m.LabelField) {
		return m.LabelField
	}
	return "name"
}

// ownerMorphType is the value stored in `<morphName>_type`.
func (rc RelationContext) ownerMorphType() string {
	if rc.Owner.ModelClass != "" {
		return rc.Owner.ModelClass
	}
	return rc.Owner.Resource
}

func (r *SQLRepository) Related(ctx context.Context, rc RelationContext) ([]map[string]any, error) {
	if err := rc.validate(); err != nil {
		return nil, err
	}
	m := rc.Manager
	d := r.dialect()
	if isPivotKind(m.Kind) {
		sqlStr := fmt.Sprintf("SELECT r.* FROM %s r JOIN %s p ON p.%s = r.%s WHERE p.%s = %s",
			quoteIdent(d, m.RelatedTable), quoteIdent(d, m.PivotTable),
			quoteIdent(d, m.PivotRelatedKey), quoteIdent(d, m.relatedKey()),
			quoteIdent(d, m.PivotForeignKey), placeholder(d, 1))
		args := []any{rc.OwnerID}
		if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
			sqlStr += fmt.Sprintf(" AND p.%s = %s", quoteIdent(d, m.MorphName+"_type"), placeholder(d, 2))
			args = append(args, rc.ownerMorphType())
		}
		rows, err := r.db().QueryContext(ctx, sqlStr, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanRows(rows)
	}
	return nil, fmt.Errorf("relation kind %q: not implemented yet", m.Kind)
}

func (r *SQLRepository) Available(ctx context.Context, rc RelationContext) ([]Option, error) {
	if err := rc.validate(); err != nil {
		return nil, err
	}
	m := rc.Manager
	d := r.dialect()
	if !isPivotKind(m.Kind) {
		return []Option{}, nil
	}
	sqlStr := fmt.Sprintf("SELECT r.%s, r.%s FROM %s r WHERE r.%s NOT IN (SELECT p.%s FROM %s p WHERE p.%s = %s)",
		quoteIdent(d, m.relatedKey()), quoteIdent(d, m.relatedLabel()),
		quoteIdent(d, m.RelatedTable), quoteIdent(d, m.relatedKey()),
		quoteIdent(d, m.PivotRelatedKey), quoteIdent(d, m.PivotTable),
		quoteIdent(d, m.PivotForeignKey), placeholder(d, 1))
	args := []any{rc.OwnerID}
	if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
		sqlStr += fmt.Sprintf(" AND p.%s = %s", quoteIdent(d, m.MorphName+"_type"), placeholder(d, 2))
		args = append(args, rc.ownerMorphType())
	}
	sqlStr += " ORDER BY r." + quoteIdent(d, m.relatedLabel())
	rows, err := r.db().QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Option{}
	for rows.Next() {
		var val any
		var label string
		if err := rows.Scan(&val, &label); err != nil {
			return nil, err
		}
		out = append(out, Option{Value: val, Label: label})
	}
	return out, rows.Err()
}

func (r *SQLRepository) Attach(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error {
	if err := rc.validate(); err != nil {
		return err
	}
	if !isPivotKind(rc.Manager.Kind) {
		return fmt.Errorf("attach: not a pivot relation")
	}
	if relatedID == "" {
		return fmt.Errorf("attach: related id required")
	}
	m := rc.Manager
	d := r.dialect()
	cols := []string{m.PivotForeignKey, m.PivotRelatedKey}
	args := []any{rc.OwnerID, relatedID}
	if m.Kind == "morphToMany" && IsValidIdentifier(m.MorphName) {
		cols = append(cols, m.MorphName+"_type")
		args = append(args, rc.ownerMorphType())
	}
	for _, f := range m.PivotFields {
		if !IsValidIdentifier(f.Name) {
			continue
		}
		cols = append(cols, f.Name)
		args = append(args, pivot[f.Name])
	}
	ph := make([]string, len(cols))
	for i := range cols {
		ph[i] = placeholder(d, i+1)
	}
	sqlStr := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quoteIdent(d, m.PivotTable), quoteCols(d, cols), joinComma(ph))
	_, err := r.db().ExecContext(ctx, sqlStr, args...)
	return err
}

func (r *SQLRepository) Detach(ctx context.Context, rc RelationContext, relatedID string) error {
	if err := rc.validate(); err != nil {
		return err
	}
	if !isPivotKind(rc.Manager.Kind) {
		return fmt.Errorf("detach: not a pivot relation")
	}
	m := rc.Manager
	d := r.dialect()
	sqlStr := fmt.Sprintf("DELETE FROM %s WHERE %s = %s AND %s = %s",
		quoteIdent(d, m.PivotTable), quoteIdent(d, m.PivotForeignKey), placeholder(d, 1),
		quoteIdent(d, m.PivotRelatedKey), placeholder(d, 2))
	_, err := r.db().ExecContext(ctx, sqlStr, rc.OwnerID, relatedID)
	return err
}

func (r *SQLRepository) Sync(ctx context.Context, rc RelationContext, relatedIDs []string, pivot map[string]map[string]any) error {
	current, err := r.Related(ctx, rc)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(relatedIDs))
	seen := map[string]bool{}
	for _, id := range relatedIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	have := map[string]bool{}
	for _, rec := range current {
		id := toString(rec[rc.Manager.relatedKey()])
		have[id] = true
		if !want[id] {
			if err := r.Detach(ctx, rc, id); err != nil {
				return err
			}
		}
	}
	for _, id := range ids {
		if !have[id] {
			if err := r.Attach(ctx, rc, id, pivot[id]); err != nil {
				return err
			}
			continue
		}
		if err := r.updatePivot(ctx, rc, id, pivot[id]); err != nil {
			return err
		}
	}
	return nil
}

// updatePivot writes whitelisted pivot columns for an already-attached relation.
func (r *SQLRepository) updatePivot(ctx context.Context, rc RelationContext, relatedID string, pivot map[string]any) error {
	m := rc.Manager
	d := r.dialect()
	var sets []string
	var vals []any
	n := 0
	for _, f := range m.PivotFields {
		if !IsValidIdentifier(f.Name) {
			continue
		}
		sets = append(sets, quoteIdent(d, f.Name)+" = "+placeholder(d, n+1))
		vals = append(vals, pivot[f.Name])
		n++
	}
	if n == 0 {
		return nil // no valid pivot columns to update
	}
	sqlStr := fmt.Sprintf("UPDATE %s SET %s WHERE %s = %s AND %s = %s",
		quoteIdent(d, m.PivotTable), joinComma(sets),
		quoteIdent(d, m.PivotForeignKey), placeholder(d, n+1),
		quoteIdent(d, m.PivotRelatedKey), placeholder(d, n+2))
	_, err := r.db().ExecContext(ctx, sqlStr, append(vals, rc.OwnerID, relatedID)...)
	return err
}

// remaining methods (CreateRelated/UpdateRelated/DeleteRelated) are Task 3.
