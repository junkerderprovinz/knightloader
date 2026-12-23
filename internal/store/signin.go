package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	"github.com/junkerderprovinz/parleyport/kit/signin"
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
	if ok, err := s.hasSignIn(); err != nil || !ok {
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

// ReplaceSignInFrom puts the sign-in documents of the database at path in
// place of this one's, for a restore that keeps the sign-in it replaces.
func (s *Store) ReplaceSignInFrom(path string) error {
	if err := s.DropSignIn(); err != nil {
		return err
	}
	docs, err := signInDocsIn(path)
	if err != nil || docs == nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("store: ReplaceSignInFrom: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(sqlstore.Schema(SignInTable)); err != nil {
		return fmt.Errorf("store: ReplaceSignInFrom: %w", err)
	}
	for _, d := range docs {
		if _, err := tx.Exec(`INSERT INTO `+SignInTable+` (kind, id, data) VALUES (?, ?, ?)`, d.Kind, d.ID, d.Data); err != nil {
			return fmt.Errorf("store: ReplaceSignInFrom: %w", err)
		}
	}
	return tx.Commit()
}

// signInDocsIn reads the sign-in documents of the database at path, nil where
// it has no table for them.
func signInDocsIn(path string) ([]signin.Doc, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, nil
	}
	src, err := openAsIs(path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	if ok, err := src.hasSignIn(); err != nil || !ok {
		return nil, err
	}
	rows, err := src.db.Query(`SELECT kind, id, data FROM ` + SignInTable)
	if err != nil {
		return nil, fmt.Errorf("store: reading the sign-in: %w", err)
	}
	defer rows.Close()
	docs := []signin.Doc{}
	for rows.Next() {
		var d signin.Doc
		if err := rows.Scan(&d.Kind, &d.ID, &d.Data); err != nil {
			return nil, fmt.Errorf("store: reading the sign-in: %w", err)
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

// DropSignIn removes the sign-in documents, so the next start imports the
// sign-in from auth.json again.
func (s *Store) DropSignIn() error {
	if _, err := s.db.Exec(`DROP TABLE IF EXISTS ` + SignInTable); err != nil {
		return fmt.Errorf("store: DropSignIn: %w", err)
	}
	return nil
}

func (s *Store) hasSignIn() (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, SignInTable).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("store: looking for the sign-in: %w", err)
	}
	return n > 0, nil
}

// DropSignInPasskeys removes the passkeys from the sign-in documents, which
// a restore never takes from a backup.
func (s *Store) DropSignInPasskeys() error {
	if ok, err := s.hasSignIn(); err != nil || !ok {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM ` + SignInTable + ` WHERE kind = 'passkey'`); err != nil {
		return fmt.Errorf("store: DropSignInPasskeys: %w", err)
	}
	return nil
}

// SignInPasswordIn is SignInHasPassword for the database at path, opened
// without bringing it to this build's schema.
func SignInPasswordIn(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		return false, nil
	}
	s, err := openAsIs(path)
	if err != nil {
		return false, err
	}
	defer s.Close()
	return s.SignInHasPassword()
}

// SignInTokenScopes lists the scopes of every API token the sign-in keeps,
// for the health page, which says whether one of them can do a job.
func (s *Store) SignInTokenScopes() ([][]string, error) {
	if ok, err := s.hasSignIn(); err != nil || !ok {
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
