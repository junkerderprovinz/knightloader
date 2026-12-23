package lockbox

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/auth"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

func on(machine string) Options {
	return Options{Machine: func() []string { return []string{machine} }}
}

func open(t *testing.T, dir string, o Options) *Box {
	t.Helper()
	b, err := Open(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newKey(t *testing.T) *appkey.Key {
	t.Helper()
	k, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// memStore is a credential store that lives as long as the test.
type memStore struct {
	key    *appkey.Key
	broken error
}

func (s *memStore) Get() (*appkey.Key, error) { return s.key, s.broken }

func (s *memStore) Set(k *appkey.Key) error {
	if s.broken == nil {
		s.key = k
	}
	return s.broken
}

func TestANewInstallKeepsItsKeyAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	first := open(t, dir, on("board"))
	if first.Locked() || first.Key() == nil {
		t.Fatal("a new install starts without a usable key")
	}
	if got := open(t, dir, on("board")).Key().ID(); got != first.Key().ID() {
		t.Errorf("the second start has key %s, the first had %s", got, first.Key().ID())
	}
}

func TestTheKeyOfTheVariableIsTakenOver(t *testing.T) {
	dir, was := t.TempDir(), newKey(t)
	o := on("board")
	o.Env = was.Hex()
	if got := open(t, dir, o).Key().ID(); got != was.ID() {
		t.Fatalf("the install runs on key %s, the variable held %s", got, was.ID())
	}
	if got := open(t, dir, on("board")).Key().ID(); got != was.ID() {
		t.Errorf("without the variable the install runs on key %s, not %s", got, was.ID())
	}
}

func TestTheKeyInTheCredentialStoreIsTakenOver(t *testing.T) {
	dir, was := t.TempDir(), newKey(t)
	store := &memStore{key: was}
	if got := open(t, dir, Options{Store: store}).Key().ID(); got != was.ID() {
		t.Fatalf("the install runs on key %s, the store held %s", got, was.ID())
	}
	b := open(t, dir, Options{Store: store})
	if b.Locked() || b.State().Readable || b.Key().ID() != was.ID() {
		t.Error("the store does not open the sealed key by itself")
	}
}

func TestAnUnusableCredentialStoreLeavesTheKeyReadable(t *testing.T) {
	b := open(t, t.TempDir(), Options{Store: &memStore{broken: errors.New("no store")}})
	if b.Locked() || !b.State().Readable {
		t.Errorf("state = %+v, want an open key that lies readable in its file", b.State())
	}
}

func TestAMasterPasswordBecomesTheOnePassword(t *testing.T) {
	dir, was := t.TempDir(), newKey(t)
	if err := masterkey.Wrap(dir, "correct horse", was, time.Minute); err != nil {
		t.Fatal(err)
	}
	b := open(t, dir, on("board"))
	if !b.Locked() || b.Key() != nil {
		t.Fatal("a folder with a master password opens without it")
	}
	if err := b.Unlock("wrong horse"); !errors.Is(err, sealedkey.ErrWrong) {
		t.Fatalf("a wrong password answers %v", err)
	}
	if err := b.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if b.Locked() || b.Key().ID() != was.ID() {
		t.Error("the right password does not open the key it wrapped")
	}
	if masterkey.Exists(dir) {
		t.Error("the old key file is still there")
	}
	if b := open(t, dir, on("board")); b.Locked() || b.Key().ID() != was.ID() {
		t.Error("the next start on the same machine asks for the password again")
	}
	moved := open(t, dir, on("another board"))
	if !moved.Locked() {
		t.Fatal("the folder opens on another machine without the password")
	}
	if err := moved.Unlock("correct horse"); err != nil || moved.Key().ID() != was.ID() {
		t.Errorf("the password does not open the folder on another machine: %v", err)
	}
}

// sealFile puts a file into dir that only k opens.
func sealFile(t *testing.T, dir, name, purpose string, k *appkey.Key) {
	t.Helper()
	text, err := k.SealString(purpose, "content")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, name), text)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// files is every file in dir with what it holds, except the lock.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, e := range entries {
		if e.Name() == FileName+".lock" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		all[e.Name()] = string(raw)
	}
	return all
}

func sameFiles(t *testing.T, dir string, was map[string]string) {
	t.Helper()
	is := files(t, dir)
	for name, text := range was {
		if is[name] != text {
			t.Errorf("%s changed", name)
		}
	}
	for name := range is {
		if _, ok := was[name]; !ok {
			t.Errorf("%s was made", name)
		}
	}
}

func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &out
}

func TestNoNewKeyIsMadeOverFilesSealedWithALostOne(t *testing.T) {
	for name, text := range map[string]string{
		auth.FileName:      "kl-sealed:v1:abc",
		"history.json":     "kl-sealed-file:v1\nabc",
		"knightloader.db":  "not a readable database",
		"knightloader.log": "kl-sealed-line:v1:abc",
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, name), text)
		was := files(t, dir)
		if _, err := Open(dir, on("board")); !errors.Is(err, appkey.ErrMissing) {
			t.Errorf("%s: Open answers %v, want %v", name, err, appkey.ErrMissing)
		}
		sameFiles(t, dir, was)
	}
}

func TestAReadableDatabaseDoesNotKeepAnInstallFromAKey(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "knightloader.db"), "SQLite format 3\x00 and pages")
	write(t, filepath.Join(dir, "empty.db"), "")
	if open(t, dir, on("board")).Locked() {
		t.Error("the box is locked")
	}
}

func TestAVariableThatDoesNotOpenTheFolderIsRefused(t *testing.T) {
	dir := t.TempDir()
	sealFile(t, dir, auth.FileName, auth.SealPurpose, newKey(t))
	was := files(t, dir)
	o := on("board")
	o.Env = newKey(t).Hex()
	if _, err := Open(dir, o); !errors.Is(err, appkey.ErrWrongKey) {
		t.Errorf("Open answers %v, want %v", err, appkey.ErrWrongKey)
	}
	o.Env = "not a key"
	if _, err := Open(dir, o); err == nil {
		t.Error("a variable that is no key starts the app")
	}
	sameFiles(t, dir, was)
}

func TestTheStoreHelpsOutWhereTheVariableDoesNotFit(t *testing.T) {
	dir, right := t.TempDir(), newKey(t)
	sealFile(t, dir, auth.FileName, auth.SealPurpose, right)
	b := open(t, dir, Options{Env: newKey(t).Hex(), Store: &memStore{key: right}})
	if b.Key().ID() != right.ID() {
		t.Error("the install runs on a key that does not open its files")
	}
}

func TestAKeyFileFromAnotherFolderIsRefused(t *testing.T) {
	dir := t.TempDir()
	open(t, dir, on("board"))
	sealFile(t, dir, auth.FileName, auth.SealPurpose, newKey(t))
	was := files(t, dir)
	if _, err := Open(dir, on("board")); !errors.Is(err, appkey.ErrWrongKey) {
		t.Fatalf("Open answers %v, want %v", err, appkey.ErrWrongKey)
	}
	sameFiles(t, dir, was)
}

func TestAPasswordThatOpensAnotherFoldersKeyLeavesTheBoxLocked(t *testing.T) {
	dir := t.TempDir()
	if err := open(t, dir, on("board")).SetPassword(AppAccount, "correct horse"); err != nil {
		t.Fatal(err)
	}
	sealFile(t, dir, auth.FileName, auth.SealPurpose, newKey(t))
	b := open(t, dir, on("another board"))
	if err := b.Unlock("correct horse"); !errors.Is(err, appkey.ErrWrongKey) {
		t.Fatalf("Unlock answers %v, want %v", err, appkey.ErrWrongKey)
	}
	if !b.Locked() || b.Key() != nil {
		t.Error("the box hands out a key that does not open the folder")
	}
}

func TestADamagedKeyFileIsLeftAsItIs(t *testing.T) {
	for _, text := range []string{"", "{", `{"version":9}`, `{"version":1}`, `{"version":1,"key":"AAAA"}`} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, FileName), text)
		was := files(t, dir)
		o := on("board")
		o.Env = newKey(t).Hex()
		if _, err := Open(dir, o); err == nil {
			t.Errorf("%q opens", text)
		}
		store := &memStore{}
		if _, err := Open(dir, Options{Store: store}); err == nil || store.key != nil {
			t.Errorf("%q opens, or a new secret went into the store", text)
		}
		sameFiles(t, dir, was)
	}
}

func TestTheVariableIsNamedAsRemovable(t *testing.T) {
	dir, out := t.TempDir(), logged(t)
	was := newKey(t)
	o := on("board")
	o.Env = was.Hex()
	open(t, dir, o)
	if n := strings.Count(out.String(), appkey.EnvVar); n != 1 {
		t.Errorf("the first start names the variable %d times, want once:\n%s", n, out)
	}
	out.Reset()
	o.Env = newKey(t).Hex()
	if b := open(t, dir, o); b.Key().ID() != was.ID() {
		t.Error("another key in the variable replaced the one in the file")
	}
	if !strings.Contains(out.String(), "another key") {
		t.Errorf("the log does not say that the variable differs:\n%s", out)
	}
	if strings.Contains(out.String(), was.Hex()) || strings.Contains(out.String(), o.Env) {
		t.Error("the log holds a key")
	}
	o.Env = "no key at all"
	open(t, dir, o)
}

func TestTwoStartsAtOnceShareOneKey(t *testing.T) {
	dir := t.TempDir()
	ids := make([]string, 8)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			if b, err := Open(dir, on("board")); err != nil {
				t.Error(err)
			} else {
				ids[i] = b.Key().ID()
			}
		})
	}
	wg.Wait()
	if len(slices.Compact(ids)) != 1 {
		t.Errorf("the starts run on the keys %v", ids)
	}
}

func TestWhatAnInterruptedWriteLeftIsRemoved(t *testing.T) {
	dir := t.TempDir()
	open(t, dir, on("board"))
	left := filepath.Join(dir, ".key-123")
	write(t, left, `{"version":1,"key":"readable"}`)
	open(t, dir, on("board"))
	if _, err := os.Stat(left); err == nil {
		t.Error("a half-written key file is still there")
	}
}

// taken is a folder in which a master password became the one password, and
// what its master password file held.
func taken(t *testing.T, key *appkey.Key) (dir, master string) {
	t.Helper()
	dir = t.TempDir()
	if err := masterkey.Wrap(dir, "correct horse", key, time.Minute); err != nil {
		t.Fatal(err)
	}
	master = files(t, dir)[masterkey.FileName]
	if err := open(t, dir, on("board")).Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	return dir, master
}

func TestACrashWhileTheMasterPasswordIsTakenOverLosesNothing(t *testing.T) {
	was := newKey(t)

	t.Run("before the new file has its name", func(t *testing.T) {
		dir := t.TempDir()
		if err := masterkey.Wrap(dir, "correct horse", was, time.Minute); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, FileName+newSuffix), "{")
		b := open(t, dir, on("board"))
		if err := b.Unlock("correct horse"); err != nil || b.Key().ID() != was.ID() {
			t.Fatalf("the password does not open the folder: %v", err)
		}
	})

	t.Run("before the old file is gone", func(t *testing.T) {
		dir, master := taken(t, was)
		write(t, filepath.Join(dir, masterkey.FileName), master)
		if b := open(t, dir, on("board")); b.Locked() || b.Key().ID() != was.ID() {
			t.Fatal("the next start does not open the key")
		}
		if masterkey.Exists(dir) {
			t.Error("the old file stays for good")
		}
	})

	t.Run("before the key is sealed to the machine", func(t *testing.T) {
		dir, master := taken(t, was)
		write(t, filepath.Join(dir, masterkey.FileName), master)
		b := open(t, dir, on("another board"))
		if err := b.Unlock("correct horse"); err != nil || b.Key().ID() != was.ID() {
			t.Fatalf("the password does not open the folder: %v", err)
		}
		if masterkey.Exists(dir) {
			t.Error("the old file stays for good")
		}
	})
}

func TestAMasterPasswordSetByAnOlderVersionSinceIsAskedFor(t *testing.T) {
	dir, store := t.TempDir(), &memStore{}
	key := open(t, dir, Options{Store: store}).Key()
	if store.key.ID() != key.ID() {
		t.Fatal("the version before does not find the key in the store")
	}
	if err := masterkey.Wrap(dir, "correct horse", key, 0); err != nil {
		t.Fatal(err)
	}
	store.key = nil
	b := open(t, dir, Options{Store: store})
	if !b.Locked() {
		t.Fatal("the folder opens without the password")
	}
	if err := b.Unlock("correct horse"); err != nil || b.Key().ID() != key.ID() {
		t.Fatalf("the password does not open the folder: %v", err)
	}
	if !b.HasPassword(AppAccount) || masterkey.Exists(dir) {
		t.Error("the master password was not taken over")
	}
}

func TestAMasterPasswordOfAnotherKeyIsLeftAlone(t *testing.T) {
	dir, out := t.TempDir(), logged(t)
	key := open(t, dir, on("board")).Key()
	if err := masterkey.Wrap(dir, "correct horse", newKey(t), 0); err != nil {
		t.Fatal(err)
	}
	if b := open(t, dir, on("board")); b.Locked() || b.Key().ID() != key.ID() {
		t.Error("the install does not run on the key of its file")
	}
	if !masterkey.Exists(dir) || !strings.Contains(out.String(), masterkey.FileName) {
		t.Error("the other file is gone, or nothing was said")
	}
}

func TestAMasterPasswordWhoseKeyDoesNotOpenTheFolderChangesNothing(t *testing.T) {
	dir := t.TempDir()
	if err := masterkey.Wrap(dir, "correct horse", newKey(t), 0); err != nil {
		t.Fatal(err)
	}
	sealFile(t, dir, auth.FileName, auth.SealPurpose, newKey(t))
	was := files(t, dir)
	if err := open(t, dir, on("board")).Unlock("correct horse"); !errors.Is(err, appkey.ErrWrongKey) {
		t.Fatalf("Unlock answers %v, want %v", err, appkey.ErrWrongKey)
	}
	sameFiles(t, dir, was)
}

func TestAKeyWithoutAPasswordStaysWithItsStore(t *testing.T) {
	dir, store := t.TempDir(), &memStore{}
	open(t, dir, Options{Store: store})
	was := files(t, dir)
	empty := &memStore{}
	if _, err := Open(dir, Options{Store: empty}); !errors.Is(err, ErrBoundElsewhere) {
		t.Fatalf("Open answers %v, want %v", err, ErrBoundElsewhere)
	}
	if empty.key != nil {
		t.Error("a new secret went into the store, over the one that may come back")
	}
	sameFiles(t, dir, was)
	open(t, dir, Options{Store: store})
}

func TestAPasswordOpensTheFolderWithAnEmptyStore(t *testing.T) {
	dir := t.TempDir()
	b := open(t, dir, Options{Store: &memStore{}})
	if err := b.SetPassword(AppAccount, "correct horse"); err != nil {
		t.Fatal(err)
	}
	store := &memStore{}
	moved := open(t, dir, Options{Store: store})
	if err := moved.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if again := open(t, dir, Options{Store: store}); again.Locked() || again.State().Readable {
		t.Errorf("state = %+v, want the new store to open the key", again.State())
	}
}

// follower notes what the passwords ask for.
type follower struct {
	mu    sync.Mutex
	forms []bool
	locks map[string]string
	err   error
}

func (f *follower) Reseal() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forms = append(f.forms, sealed.On())
	return f.err
}

func (f *follower) LockBackups(account, password string) error {
	if f.locks == nil {
		f.locks = map[string]string{}
	}
	f.locks[account] = password
	return nil
}

func (f *follower) UnlockBackups(account string) error {
	delete(f.locks, account)
	return nil
}

func TestWhatIsOnDiskFollowsThePasswords(t *testing.T) {
	dir := t.TempDir()
	b, f := open(t, dir, on("board")), &follower{}
	b.Serve(f)
	b.Wait()
	if err := b.SetPassword("owner", "first"); err != nil {
		t.Fatal(err)
	}
	b.Wait()
	if !b.State().Recoverable || !sealed.On() || f.locks["owner"] != "first" {
		t.Fatalf("after the first password: state %+v, sealed %v, locks %v", b.State(), sealed.On(), f.locks)
	}
	for _, step := range []func() error{
		func() error { return b.SetPassword("owner", "second") },
		func() error { return b.SetPassword("guest", "third") },
		func() error { return b.RemovePassword("owner") },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	b.Wait()
	if !sealed.On() || len(f.locks) != 1 || f.locks["guest"] != "third" {
		t.Fatalf("with one password left: sealed %v, locks %v", sealed.On(), f.locks)
	}
	if err := b.RemovePassword("guest"); err != nil {
		t.Fatal(err)
	}
	b.Wait()
	if sealed.On() || b.State().Recoverable || len(f.locks) != 0 {
		t.Errorf("without a password: sealed %v, state %+v, locks %v", sealed.On(), b.State(), f.locks)
	}
	if want := []bool{false, true, false}; !slices.Equal(f.forms, want) {
		t.Errorf("the files were brought into the forms %v, want %v", f.forms, want)
	}
}

func TestTheNextStartTriesAgainWhatDidNotFollow(t *testing.T) {
	dir, out := t.TempDir(), logged(t)
	b := open(t, dir, on("board"))
	b.Serve(&follower{err: errors.New("a file is in use")})
	if err := b.SetPassword("owner", "first"); err != nil {
		t.Fatal(err)
	}
	b.Wait()
	if !strings.Contains(out.String(), "a file is in use") {
		t.Errorf("the log does not name what failed:\n%s", out)
	}
	f := &follower{}
	next := open(t, dir, on("board"))
	next.Serve(f)
	next.Wait()
	if !slices.Equal(f.forms, []bool{true}) {
		t.Errorf("the next start brought the files into the forms %v, want them sealed", f.forms)
	}
}

func TestEachRecoveryCodeOpensTheFolderOnce(t *testing.T) {
	dir := t.TempDir()
	b := open(t, dir, on("board"))
	if _, err := b.NewCodes(); !errors.Is(err, sealedkey.ErrNoPassword) {
		t.Fatalf("codes without a password answer %v", err)
	}
	if err := b.SetPassword("owner", "first"); err != nil {
		t.Fatal(err)
	}
	codes, err := b.NewCodes()
	if err != nil || len(codes) != 5 || b.State().Codes != 5 {
		t.Fatalf("%d codes, state %+v: %v", len(codes), b.State(), err)
	}
	if err := open(t, dir, on("second")).Unlock(codes[2]); err != nil {
		t.Fatal(err)
	}
	third := open(t, dir, on("third"))
	if err := third.Unlock(codes[2]); !errors.Is(err, sealedkey.ErrWrong) {
		t.Errorf("a used code answers %v", err)
	}
	if err := third.Unlock(codes[0]); err != nil || third.State().Codes != 3 {
		t.Errorf("state %+v after two of five codes: %v", third.State(), err)
	}
}

func TestTheAppPasswordChangesOnlyWithTheOneInForce(t *testing.T) {
	dir := t.TempDir()
	b := open(t, dir, on("board"))
	if err := b.ChangeAppPassword("", "first"); err != nil || !b.HasPassword(AppAccount) {
		t.Fatalf("the first password: %v", err)
	}
	for _, wrong := range []string{"", "second"} {
		if err := b.ChangeAppPassword(wrong, "second"); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("a change with %q answers %v", wrong, err)
		}
	}
	if err := b.ChangeAppPassword("first", "second"); err != nil {
		t.Fatal(err)
	}
	if b.Fits(AppAccount, "first") || !b.Fits(AppAccount, "second") || b.Fits("owner", "second") {
		t.Error("the password in force is not the second one of the app alone")
	}
	if err := b.ChangeAppPassword("second", ""); err != nil || b.State().Recoverable {
		t.Errorf("state %+v after the password was removed: %v", b.State(), err)
	}
	left, err := filepath.Glob(filepath.Join(dir, ".key-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("checking passwords left %v: %v", left, err)
	}
}

func TestALockedBoxTakesNoChange(t *testing.T) {
	dir := t.TempDir()
	if err := open(t, dir, on("board")).SetPassword("owner", "first"); err != nil {
		t.Fatal(err)
	}
	b := open(t, dir, on("another board"))
	_, codes := b.NewCodes()
	for _, err := range []error{b.SetPassword("owner", "second"), b.RemovePassword("owner"), codes} {
		if !errors.Is(err, sealedkey.ErrLocked) {
			t.Errorf("a locked box answers %v", err)
		}
	}
}

func TestReadingTheKeyLeavesItsFileAlone(t *testing.T) {
	dir := t.TempDir()
	never := func() (string, error) { return "", errors.New("asked") }
	if key, err := ReadKey(dir, sealedkey.MachineIDs, never); key != nil || err != nil {
		t.Fatalf("a folder without a key answers %v, %v", key, err)
	}
	b := open(t, dir, on("board"))
	if key, err := ReadKey(dir, sealedkey.MachineIDs, never); err != nil || key.ID() != b.Key().ID() {
		t.Fatalf("a readable key is not read: %v", err)
	}
	if err := b.SetPassword("owner", "first"); err != nil {
		t.Fatal(err)
	}
	codes, err := b.NewCodes()
	if err != nil {
		t.Fatal(err)
	}
	was := files(t, dir)
	for _, secret := range []string{"first", codes[0], codes[0]} {
		key, err := ReadKey(dir, sealedkey.MachineIDs, func() (string, error) { return secret, nil })
		if err != nil || key.ID() != b.Key().ID() {
			t.Fatalf("the key is not read: %v", err)
		}
	}
	if _, err := ReadKey(dir, sealedkey.MachineIDs, func() (string, error) { return "second", nil }); !errors.Is(err, sealedkey.ErrWrong) {
		t.Errorf("a wrong password answers %v", err)
	}
	sameFiles(t, dir, was)
}

func TestARecoveryCodeStandsInForAForgottenPassword(t *testing.T) {
	b := open(t, t.TempDir(), on("board"))
	if err := b.SetPassword(AppAccount, "forgotten"); err != nil {
		t.Fatal(err)
	}
	codes, err := b.NewCodes()
	if err != nil {
		t.Fatal(err)
	}
	if !b.AppPassword().Fits(codes[1]) || b.Fits(AppAccount, codes[1]) {
		t.Error("the code does not open the window, or counts as the password itself")
	}
	if err := b.ChangeAppPassword(codes[1], "remembered"); err != nil {
		t.Fatal(err)
	}
	if !b.Fits(AppAccount, "remembered") {
		t.Error("the new password is not in force")
	}
}
