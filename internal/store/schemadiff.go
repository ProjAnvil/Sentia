// Package store: schema snapshot diff (A4).
// Snapshot JSON shape: {"tables":[{"name":"t","columns":[{"name","type","notnull","dflt","pk"}]}]}
package store

import (
	"encoding/json"
	"sort"
)

type colDef struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	NotNull bool   `json:"notnull"`
	Dflt    string `json:"dflt"`
	PK      bool   `json:"pk"`
}

type tableDef struct {
	Name    string   `json:"name"`
	Columns []colDef `json:"columns"`
}

type schemaDoc struct {
	Tables []tableDef `json:"tables"`
}

type schemaDiff struct {
	AddedTables    []string            `json:"added_tables"`
	RemovedTables  []string            `json:"removed_tables"`
	AddedColumns   map[string][]string `json:"added_columns"`
	RemovedColumns map[string][]string `json:"removed_columns"`
	ChangedColumns map[string][]string `json:"changed_columns"`
}

// SchemaDiffJSON compares two snapshots and returns the difference JSON; an empty prev yields an empty diff.
func SchemaDiffJSON(prev, cur string) string {
	d := schemaDiff{
		AddedTables:    []string{},
		RemovedTables:  []string{},
		AddedColumns:   map[string][]string{},
		RemovedColumns: map[string][]string{},
		ChangedColumns: map[string][]string{},
	}
	if prev == "" {
		b, _ := json.Marshal(d)
		return string(b)
	}
	var a, b schemaDoc
	if json.Unmarshal([]byte(prev), &a) != nil || json.Unmarshal([]byte(cur), &b) != nil {
		return "{}"
	}
	am := map[string]tableDef{}
	for _, t := range a.Tables {
		am[t.Name] = t
	}
	bm := map[string]tableDef{}
	for _, t := range b.Tables {
		bm[t.Name] = t
	}
	tn := []string{}
	for n := range bm {
		tn = append(tn, n)
	}
	sort.Strings(tn)
	for _, n := range tn {
		t, ok := am[n]
		if !ok {
			d.AddedTables = append(d.AddedTables, n)
			continue
		}
		ac := map[string]colDef{}
		for _, c := range t.Columns {
			ac[c.Name] = c
		}
		for _, c := range bm[n].Columns {
			oc, ok := ac[c.Name]
			if !ok {
				d.AddedColumns[n] = append(d.AddedColumns[n], c.Name)
				continue
			}
			if oc != c {
				d.ChangedColumns[n] = append(d.ChangedColumns[n], c.Name)
			}
			delete(ac, c.Name)
		}
		for name := range ac {
			d.RemovedColumns[n] = append(d.RemovedColumns[n], name)
		}
	}
	for n := range am {
		if _, ok := bm[n]; !ok {
			d.RemovedTables = append(d.RemovedTables, n)
		}
	}
	sort.Strings(d.AddedTables)
	sort.Strings(d.RemovedTables)
	out, _ := json.Marshal(d)
	return string(out)
}
