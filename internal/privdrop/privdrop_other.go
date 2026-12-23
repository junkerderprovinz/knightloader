//go:build !linux

package privdrop

import "github.com/junkerderprovinz/parleyport/kit/sealedkey"

// Drop does nothing outside Linux. The image is Linux only, and the desktop
// builds run under the account that started them.
func Drop([]string) (Result, error) { return Result{}, nil }

// MachineIDs is sealedkey.MachineIDs.
func MachineIDs() []string { return sealedkey.MachineIDs() }
