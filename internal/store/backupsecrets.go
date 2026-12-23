package store

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// StripSecretsIn empties the task passwords in db, a backup's copy of the
// store, takes the logins out of the links it keeps and drops its sign-in, for
// a backup that goes without its secrets. It returns the tasks that had a
// password. The database is rebuilt, so none of them stays behind on a free
// page.
func StripSecretsIn(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT id FROM tasks WHERE password != '' OR download_password != '' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
	}
	for _, stmt := range []string{
		`PRAGMA secure_delete = ON`,
		`UPDATE tasks SET password = '', download_password = '' WHERE password != '' OR download_password != ''`,
		`DROP TABLE IF EXISTS ` + SignInTable,
	} {
		if _, err := db.Exec(stmt); err != nil {
			return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
		}
	}
	for _, c := range linkColumns {
		if err := dropLogins(db, c.table, c.key, c.columns); err != nil {
			return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
		}
	}
	if _, err := db.Exec(`VACUUM`); err != nil {
		return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
	}
	return ids, nil
}

// linkColumns are the columns that can hold a link, by table and its key. A
// link without a file name is its own name, so the names are among them.
var linkColumns = []struct {
	table, key string
	columns    []string
}{
	{"tasks", "id", []string{"url", "source", "name", "package", "filename"}},
	{"history", "id", []string{"url", "name", "package"}},
	{mediaTable, "task_id", []string{"url", "name"}},
}

// dropLogins rewrites every value of columns in table that holds an address
// with a login in it to the same text without the login.
func dropLogins(db *sql.DB, table, key string, columns []string) error {
	where := make([]string, len(columns))
	for i, c := range columns {
		where[i] = c + ` LIKE '%://%@%'`
	}
	rows, err := db.Query(`SELECT ` + key + `, ` + strings.Join(columns, ", ") + ` FROM ` + table + ` WHERE ` + strings.Join(where, " OR "))
	if err != nil {
		return err
	}
	type change struct {
		key    string
		values []any
	}
	var changes []change
	for rows.Next() {
		var id string
		values := make([]sql.NullString, len(columns))
		dest := []any{&id}
		for i := range values {
			dest = append(dest, &values[i])
		}
		if err := rows.Scan(dest...); err != nil {
			rows.Close()
			return err
		}
		c := change{key: id}
		for _, v := range values {
			if v.Valid {
				v.String = core.WithoutSignIn(v.String)
			}
			c.values = append(c.values, v)
		}
		changes = append(changes, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	set := make([]string, len(columns))
	for i, c := range columns {
		set[i] = c + ` = ?`
	}
	update := `UPDATE ` + table + ` SET ` + strings.Join(set, ", ") + ` WHERE ` + key + ` = ?`
	for _, c := range changes {
		if _, err := db.Exec(update, append(c.values, c.key)...); err != nil {
			return err
		}
	}
	return nil
}

// TasksWithPasswords lists the tasks that keep an archive or a download
// password.
func (s *Store) TasksWithPasswords() ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM tasks WHERE password != '' OR download_password != '' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("store: TasksWithPasswords: %w", err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("store: TasksWithPasswords: %w", err)
	}
	return ids, nil
}

// KeepPasswordsFrom gives each task here without a password the passwords of
// the same task in live, the store a restore of a backup made without them is
// about to replace. Both are sealed with the same key, the running instance's,
// so the values move as they are. A nil live has none.
func (s *Store) KeepPasswordsFrom(live *sql.DB) error {
	if live == nil {
		return nil
	}
	err := copyRows(live, `SELECT password, download_password, id FROM tasks WHERE password != '' OR download_password != ''`,
		s.db.DB, `UPDATE tasks SET password = ?, download_password = ? WHERE id = ? AND password = '' AND download_password = ''`)
	if err != nil {
		return fmt.Errorf("store: KeepPasswordsFrom: %w", err)
	}
	return nil
}

// copyRows runs insert in to for every row query finds in from. The two may
// use different SQLite drivers and an encryption of their own, which ATTACH
// cannot bridge.
func copyRows(from *sql.DB, query string, to *sql.DB, insert string) error {
	rows, err := from.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	tx, err := to.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	values, dest := make([]any, len(columns)), make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		for i, v := range values {
			// The driver hands out an empty blob as a nil slice, which would
			// go in as NULL.
			if b, ok := v.([]byte); ok && b == nil {
				values[i] = []byte{}
			}
		}
		if _, err := tx.Exec(insert, values...); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return tx.Commit()
}

func hasTable(db *sql.DB, name string) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&n)
	return n > 0, err
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
