package schedtask

import (
	"errors"
	"fmt"
	"runtime"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	daclInformation = 4
	taskRunning     = 4

	sFalse        = 0x00000001
	changedMode   = 0x80010106
	accessDenied  = 0x80070005
	fileNotFound  = 0x80070002
	pathNotFound  = 0x80070003
	dispException = 0x80020009
)

// AllowSignedIn lets the people signed in to this computer start the task
// name in the Task Scheduler's top folder. It needs the rights to change the
// task, which the system and the administrators have, and reports whether it
// changed anything.
func AllowSignedIn(name string) (bool, error) {
	changed := false
	err := withTask(name, func(task *ole.IDispatch) error {
		v, err := oleutil.CallMethod(task, "GetSecurityDescriptor", daclInformation)
		if err != nil {
			return describe(err)
		}
		sddl, ok := withSignedIn(v.ToString())
		v.Clear()
		if !ok {
			return nil
		}
		if _, err := oleutil.CallMethod(task, "SetSecurityDescriptor", sddl, 0); err != nil {
			return describe(err)
		}
		changed = true
		return nil
	})
	return changed, err
}

// Run starts the task name now, as the account it is set to run as.
func Run(name string) error {
	return withTask(name, func(task *ole.IDispatch) error {
		v, err := oleutil.CallMethod(task, "Run", nil)
		if err != nil {
			return describe(err)
		}
		v.Clear()
		return nil
	})
}

// Running reports whether the task name is running.
func Running(name string) (bool, error) {
	running := false
	err := withTask(name, func(task *ole.IDispatch) error {
		v, err := oleutil.GetProperty(task, "State")
		if err != nil {
			return describe(err)
		}
		running = v.Val == taskRunning
		return nil
	})
	return running, err
}

// withTask hands f the task name on a thread of its own, since COM ties what
// it hands out to the thread that set it up.
func withTask(name string, f func(task *ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err == nil || hresult(err) == sFalse {
		defer ole.CoUninitialize()
	} else if hresult(err) != changedMode {
		return err
	}

	unknown, err := oleutil.CreateObject("Schedule.Service")
	if err != nil {
		return fmt.Errorf("the Task Scheduler: %w", err)
	}
	defer unknown.Release()
	service, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer service.Release()
	if _, err := oleutil.CallMethod(service, "Connect"); err != nil {
		return describe(err)
	}
	folder, err := oleutil.CallMethod(service, "GetFolder", `\`)
	if err != nil {
		return describe(err)
	}
	defer folder.Clear()
	task, err := oleutil.CallMethod(folder.ToIDispatch(), "GetTask", name)
	if err != nil {
		return describe(err)
	}
	defer task.Clear()
	return f(task.ToIDispatch())
}

// describe puts the Task Scheduler's answers this package acts on into its
// own errors.
func describe(err error) error {
	switch hresult(err) {
	case accessDenied:
		return fmt.Errorf("%w: %v", ErrDenied, err)
	case fileNotFound, pathNotFound:
		return fmt.Errorf("%w: %v", ErrNoTask, err)
	}
	return err
}

// hresult is the code behind a COM error, which a call through IDispatch
// carries in its exception.
func hresult(err error) uint32 {
	var oe *ole.OleError
	if !errors.As(err, &oe) {
		return 0
	}
	if ex, ok := oe.SubError().(ole.EXCEPINFO); ok && oe.Code() == dispException && ex.SCODE() != 0 {
		return ex.SCODE()
	}
	return uint32(oe.Code())
}
