package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

// KeepAutoUpdateIn reads and writes the AutoUpdate switch in its own file at
// path. The desktop copy installed for all users on Windows is updated by a
// task that runs as the system rather than as any user, and reads the switch
// from there.
func (s *Store) KeepAutoUpdateIn(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.autoUpdatePath = path
	s.cur.AutoUpdate = ReadAutoUpdate(path)
}

type autoUpdateFile struct {
	AutoUpdate bool `json:"autoUpdate"`
}

// ReadAutoUpdate reads the switch from a file KeepAutoUpdateIn named. A
// missing, unreadable or corrupt file reads as on, like a fresh install.
func ReadAutoUpdate(path string) bool {
	body, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	f := autoUpdateFile{AutoUpdate: true}
	if json.Unmarshal(body, &f) != nil {
		return true
	}
	return f.AutoUpdate
}

func writeAutoUpdate(path string, on bool) error {
	return writeField(path, "autoUpdate", json.RawMessage(strconv.FormatBool(on)))
}

// RequestUpdate writes the time at of an update request into the file at
// path, where the copy installed for all users keeps its switch. The task
// that updates that copy runs as the system, and this file is the one thing
// of the user's it reads.
func RequestUpdate(path string, at time.Time) error {
	stamp, err := json.Marshal(at.Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	return writeField(path, "updateRequested", stamp)
}

// UpdateRequested returns when RequestUpdate last asked for an update in the
// file at path, or the zero time.
func UpdateRequested(path string) time.Time {
	var f struct {
		UpdateRequested string `json:"updateRequested"`
	}
	body, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(body, &f) != nil {
		return time.Time{}
	}
	at, err := time.Parse(time.RFC3339Nano, f.UpdateRequested)
	if err != nil {
		return time.Time{}
	}
	return at
}

// writeField rewrites the file in place. Its folder belongs to the
// administrators and only the file itself is open to every user, so there is
// no folder to put a temporary file in. The other keys, such as the language
// a later user's first start takes, stay as they were.
func writeField(path, key string, value json.RawMessage) error {
	var fields map[string]json.RawMessage
	if old, err := os.ReadFile(path); err == nil && json.Unmarshal(old, &fields) != nil {
		fields = nil
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	fields[key] = value
	body, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(body, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
