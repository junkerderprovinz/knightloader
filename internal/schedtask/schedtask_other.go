//go:build !windows

package schedtask

// Scheduled tasks are what the Windows installer sets up; elsewhere there is
// none to find.

func AllowSignedIn(string) (bool, error) { return false, ErrNoTask }

func Run(string) error { return ErrNoTask }

func Running(string) (bool, error) { return false, ErrNoTask }
