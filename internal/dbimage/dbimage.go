// Package dbimage works on a SQLite database in memory, so a backup's content
// is checked, cleaned and restored without lying readable on disk in between.
package dbimage

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/serdes"
	"github.com/ncruces/go-sqlite3/vfs/memdb"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
)

// Image is a database in memory. Its one connection keeps what a statement
// sets for a connection.
type Image struct {
	*sql.DB
	name string
}

// New is the database whose file content is b, which it takes over.
func New(b []byte) (*Image, error) {
	i := &Image{name: rand.Text()}
	memdb.Create(i.name, b)
	db, err := i.open()
	if err != nil {
		memdb.Delete(i.name)
		return nil, err
	}
	i.DB = db
	return i, nil
}

// Read loads the database file at path, encrypted with key or in the clear.
func Read(path string, key *appkey.Key) (*Image, error) {
	db, err := OpenFile(path, key)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	b, err := content(db.DB)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return New(b)
}

// OpenFile opens the database file at path in the form it has.
func OpenFile(path string, key *appkey.Key) (*sealeddb.DB, error) {
	encrypted, err := Encrypted(path)
	if err != nil {
		return nil, err
	}
	o := sealeddb.Options{Clear: !encrypted}
	if key != nil {
		o.Key = key.Bytes()
	}
	return sealeddb.Open(context.Background(), sealed.DatabasePath(path), o)
}

// Encrypted reports whether the file at path is no database in the clear.
func Encrypted(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	const magic = "SQLite format 3\x00"
	head := make([]byte, len(magic))
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	return n > 0 && !bytes.Equal(head[:n], []byte(magic)), nil
}

// open connects to the image. What its tables bring along, a default or a
// check, may call no function with side effects.
func (i *Image) open() (*sql.DB, error) {
	db, err := driver.Open("file:/"+i.name+"?vfs=memdb", func(c *sqlite3.Conn) error {
		return c.Exec(`PRAGMA trusted_schema = OFF`)
	})
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Reconnect opens the image anew, for a schema changed behind SQLite's back.
func (i *Image) Reconnect() error {
	db, err := i.open()
	if err != nil {
		return err
	}
	old := i.DB
	i.DB = db
	return old.Close()
}

// Bytes is the image as the content of a file.
func (i *Image) Bytes() ([]byte, error) { return content(i.DB) }

func content(db *sql.DB) ([]byte, error) {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var b []byte
	err = conn.Raw(func(c any) error {
		b, err = serdes.Serialize(c.(driver.Conn).Raw(), "main")
		return err
	})
	return b, err
}

// WriteTo writes the image to a new file at path, in the form package sealed
// has in use, and reads it back.
func (i *Image) WriteTo(path string) error {
	ctx := context.Background()
	if err := sealed.CopyDatabase(ctx, &sealeddb.DB{DB: i.DB}, path); err != nil {
		return err
	}
	db, err := sealed.Database(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check(1)`).Scan(&result); err != nil {
		return fmt.Errorf("read back %s: %w", path, err)
	}
	if result != "ok" {
		return fmt.Errorf("read back %s: %s", path, result)
	}
	return nil
}

// Close frees the image.
func (i *Image) Close() error {
	memdb.Delete(i.name)
	return i.DB.Close()
}
