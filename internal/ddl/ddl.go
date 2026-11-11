// Package ddl implements read-only database schema perception (A4).
// SQLite reads sqlite_master; MySQL/PG go through information_schema. Probing is read-only throughout.
package ddl

import (
	"database/sql"
	"encoding/json"
	"fmt"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/ncruces/go-sqlite3/driver"
)

type Column struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	NotNull bool   `json:"notnull"`
	Dflt    string `json:"dflt"`
	PK      bool   `json:"pk"`
}

type Table struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}

type Snapshot struct {
	Tables []Table `json:"tables"`
}

// SnapshotDB performs read-only introspection of the DSN by type, producing the snapshot JSON.
func SnapshotDB(dbType, dsn string) (string, error) {
	var snap Snapshot
	var err error
	switch dbType {
	case "sqlite":
		snap, err = snapshotSQLite(dsn)
	case "mysql":
		snap, err = snapshotInformationSchema("mysql", dsn)
	case "postgres":
		snap, err = snapshotInformationSchema("postgres", dsn)
	default:
		return "", fmt.Errorf("unsupported DB type: %s", dbType)
	}
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(snap)
	return string(b), err
}

func snapshotSQLite(path string) (Snapshot, error) {
	db, err := sql.Open("sqlite3", "file:"+path+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return Snapshot{}, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return Snapshot{}, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return Snapshot{}, err
		}
		names = append(names, n)
	}
	snap := Snapshot{Tables: []Table{}}
	for _, n := range names {
		t := Table{Name: n, Columns: []Column{}}
		cols, err := db.Query(`SELECT name,type,"notnull",dflt_value,pk FROM pragma_table_info(?)`, n)
		if err != nil {
			return snap, err
		}
		for cols.Next() {
			var c Column
			var nn, pk int
			var dflt sql.NullString
			if err := cols.Scan(&c.Name, &c.Type, &nn, &dflt, &pk); err != nil {
				cols.Close()
				return snap, err
			}
			c.NotNull = nn == 1
			c.PK = pk == 1
			if dflt.Valid {
				c.Dflt = dflt.String
			}
			t.Columns = append(t.Columns, c)
		}
		cols.Close()
		snap.Tables = append(snap.Tables, t)
	}
	return snap, nil
}

func snapshotInformationSchema(kind, dsn string) (Snapshot, error) {
	var driverName string
	var query string
	switch kind {
	case "mysql":
		driverName = "mysql"
		query = `SELECT table_name,column_name,column_type,is_nullable,column_default,column_key
		  FROM information_schema.columns WHERE table_schema=DATABASE() ORDER BY table_name,ordinal_position`
	case "postgres":
		driverName = "postgres"
		query = `SELECT table_name,column_name,data_type,is_nullable,column_default,''
		  FROM information_schema.columns WHERE table_schema='public' ORDER BY table_name,ordinal_position`
	}
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return Snapshot{}, err
	}
	defer db.Close()
	rows, err := db.Query(query)
	if err != nil {
		return Snapshot{}, err
	}
	defer rows.Close()
	byTable := map[string]*Table{}
	order := []string{}
	for rows.Next() {
		var table, col, typ, nullable string
		var dflt, key sql.NullString
		if err := rows.Scan(&table, &col, &typ, &nullable, &dflt, &key); err != nil {
			return Snapshot{}, err
		}
		t, ok := byTable[table]
		if !ok {
			t = &Table{Name: table, Columns: []Column{}}
			byTable[table] = t
			order = append(order, table)
		}
		c := Column{Name: col, Type: typ, NotNull: nullable == "NO"}
		if dflt.Valid {
			c.Dflt = dflt.String
		}
		if key.Valid && key.String == "PRI" {
			c.PK = true
		}
		t.Columns = append(t.Columns, c)
	}
	snap := Snapshot{Tables: []Table{}}
	for _, n := range order {
		snap.Tables = append(snap.Tables, *byTable[n])
	}
	return snap, rows.Err()
}
