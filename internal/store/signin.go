package store

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
	"github.com/junkerderprovinz/parleyport/kit/signin/sqlstore"
)

// SignInTable is where the kit's sign-in keeps its documents. It sits outside
// the numbered migrations, so the version before the kit still opens a
// database that has it.
const SignInTable = "signin_docs"

// DB is the database, for the kit's sign-in, which keeps its documents in
// SignInTable on the same connection.
func (s *Store) DB() *sql.DB { return s.db.DB }

// SignInHasPassword reports whether the sign-in documents hold an account
// with a password, its own or one the kit took over and has not rewritten yet.
func (s *Store) SignInHasPassword() (bool, error) {
	if ok, err := hasSignIn(s.db.DB); err != nil || !ok {
		return false, err
	}
	rows, err := s.db.Query(`SELECT data FROM ` + SignInTable + ` WHERE kind = 'account'`)
	if err != nil {
		return false, fmt.Errorf("store: reading the sign-in: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return false, fmt.Errorf("store: reading the sign-in: %w", err)
		}
		var acc struct {
			Password       string `json:"password"`
			LegacyPassword string `json:"legacyPassword"`
		}
		if json.Unmarshal(b, &acc) == nil && (acc.Password != "" || acc.LegacyPassword != "") {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ReplaceSignInFrom puts the sign-in documents of live in place of this one's,
// for a restore that keeps the sign-in it replaces. A nil live has none.
func (s *Store) ReplaceSignInFrom(live *sql.DB) error {
	if err := s.DropSignIn(); err != nil || live == nil {
		return err
	}
	if ok, err := hasSignIn(live); err != nil || !ok {
		return err
	}
	if _, err := s.db.Exec(sqlstore.Schema(SignInTable)); err != nil {
		return fmt.Errorf("store: ReplaceSignInFrom: %w", err)
	}
	if err := copyRows(live, `SELECT kind, id, data FROM `+SignInTable, s.db.DB, `INSERT INTO `+SignInTable+` (kind, id, data) VALUES (?, ?, ?)`); err != nil {
		return fmt.Errorf("store: ReplaceSignInFrom: %w", err)
	}
	return nil
}

// DropSignIn removes the sign-in documents, so the next start imports the
// sign-in from auth.json again.
func (s *Store) DropSignIn() error {
	if _, err := s.db.Exec(`DROP TABLE IF EXISTS ` + SignInTable); err != nil {
		return fmt.Errorf("store: DropSignIn: %w", err)
	}
	return nil
}

func hasSignIn(db *sql.DB) (bool, error) {
	ok, err := hasTable(db, SignInTable)
	if err != nil {
		return false, fmt.Errorf("store: looking for the sign-in: %w", err)
	}
	return ok, nil
}

// DropSignInPasskeys removes the passkeys from the sign-in documents, which
// a restore never takes from a backup.
func (s *Store) DropSignInPasskeys() error {
	if ok, err := hasSignIn(s.db.DB); err != nil || !ok {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM ` + SignInTable + ` WHERE kind = 'passkey'`); err != nil {
		return fmt.Errorf("store: DropSignInPasskeys: %w", err)
	}
	return nil
}

// SignInPasswordIn is SignInHasPassword for db as it is, without bringing it
// to this build's schema.
func SignInPasswordIn(db *sql.DB) (bool, error) {
	return (&Store{db: &sealeddb.DB{DB: db}}).SignInHasPassword()
}

// SignInTokenScopes lists the scopes of every API token the sign-in keeps,
// for the health page, which says whether one of them can do a job.
func (s *Store) SignInTokenScopes() ([][]string, error) {
	if ok, err := hasSignIn(s.db.DB); err != nil || !ok {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT data FROM ` + SignInTable + ` WHERE kind = 'token'`)
	if err != nil {
		return nil, fmt.Errorf("store: reading the sign-in: %w", err)
	}
	defer rows.Close()
	var out [][]string
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return nil, fmt.Errorf("store: reading the sign-in: %w", err)
		}
		var t struct {
			Scopes []string `json:"scopes"`
		}
		if json.Unmarshal(b, &t) == nil {
			out = append(out, t.Scopes)
		}
	}
	return out, rows.Err()
}
