package extract

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/extract/extracttest"
)

// The package's tests run on rardecode unless they ask for UnRAR, so a machine
// with UnRAR installed reads them the same way as one without.
func TestMain(m *testing.M) {
	UnrarPath = func() string { return "" }
	os.Exit(m.Run())
}

// withUnrar makes bin the UnRAR this test starts.
func withUnrar(t *testing.T, bin string) {
	t.Helper()
	prev := UnrarPath
	UnrarPath = func() string { return bin }
	t.Cleanup(func() { UnrarPath = prev })
}

// realUnrar is an UnRAR on this machine, from KL_UNRAR or PATH, or a skip.
func realUnrar(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("KL_UNRAR"); p != "" {
		return p
	}
	p, err := exec.LookPath(unrarName)
	if err != nil {
		t.Skip("no UnRAR on this machine")
	}
	return p
}

func TestUnrarIsAskedForNoPasswordWithoutOne(t *testing.T) {
	pw, _ := unrarPassword("linux", "")
	got := unrarArgs("/dl/set.part01.rar", "/dl/set/.unrar-1", pw)
	if !slices.Contains(got, "-p-") || slices.ContainsFunc(got, func(a string) bool { return strings.HasPrefix(a, "-p") && a != "-p-" }) {
		t.Errorf("args %q, want -p- and no other password", got)
	}
	end := got[len(got)-3:]
	if end[0] != "--" || end[1] != "/dl/set.part01.rar" || !strings.HasSuffix(end[2], string(filepath.Separator)) {
		t.Errorf("args end in %q, want --, the archive and the folder with a trailing separator", end)
	}
}

func TestUnrarReadsThePasswordWhereOtherAccountsCannot(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		if arg, input := unrarPassword(goos, "s3cret"); arg != "-p" || input != "s3cret\n" {
			t.Errorf("%s: %q with input %q, want the password as input alone", goos, arg, input)
		}
	}
	if arg, input := unrarPassword("windows", "s3cret"); arg != "-ps3cret" || input != "" {
		t.Errorf("windows: %q with input %q, want -ps3cret", arg, input)
	}
}

func TestUnrarIsStoppedOnceItWroteTooMuch(t *testing.T) {
	stage := t.TempDir()
	write(t, filepath.Join(stage, "zeros.bin"), make([]byte, 4097))
	bound.Store(&sink{ctx: t.Context(), limit: 4096})
	t.Cleanup(func() { bound.Store(nil) })
	stop := make(chan struct{})
	close(stop)
	ctx, cancel := context.WithCancelCause(t.Context())
	watchStage(stage, stop, cancel)
	if err := context.Cause(ctx); !errors.Is(err, ErrStreamTooLarge) {
		t.Errorf("the run ended with %v, want ErrStreamTooLarge", err)
	}
}

func TestUnrarRunsInAUTF8Locale(t *testing.T) {
	var all, lang string
	for _, kv := range unrarEnv() {
		if v, ok := strings.CutPrefix(kv, "LC_ALL="); ok {
			all = v
		}
		if v, ok := strings.CutPrefix(kv, "LANG="); ok {
			lang = v
		}
	}
	if !strings.HasSuffix(all, "UTF-8") || all != lang {
		t.Errorf("LC_ALL=%q LANG=%q, want one UTF-8 locale for both", all, lang)
	}
}

func TestUnrarFailuresReadLikeTheBuiltInReaders(t *testing.T) {
	const set = "/dl/Show.part01.rar"
	for _, c := range []struct {
		name   string
		code   int
		stderr string
		is     error
		part   string
	}{
		{"checksum", unrarCRC, "Show.mkv : checksum error", ErrDamaged, "Show.part01.rar"},
		{"bad archive", unrarBadArchive, "The archive is corrupt", ErrDamaged, "Show.part01.rar"},
		{"wrong password", unrarBadPassword, "The specified password is incorrect.", ErrPasswordRequired, ""},
		{"checksum from a wrong password", unrarCRC, "Checksum error in the encrypted file Show.mkv. Corrupt file or wrong password.", ErrPasswordRequired, ""},
		{"missing volume", unrarCRC, "Cannot find volume /dl/Show.part07.rar", ErrPartMissing, "Show.part07.rar"},
		{"disk full", unrarWrite, "Write error in the file Show.mkv\nNo space left on device", syscall.ENOSPC, ""},
		{"nothing inside", unrarNoFiles, "No files to extract", ErrUnsupported, "Show.part01.rar"},
	} {
		err := unrarError(c.code, c.stderr, set)
		if !errors.Is(err, c.is) {
			t.Errorf("%s: %v, want %v", c.name, err, c.is)
		}
		if got := PartOf(err); got != c.part {
			t.Errorf("%s: part %q, want %q", c.name, got, c.part)
		}
	}
}

// UnRAR 7 can say "Write error in the file" on a full disk and no more, and the
// disk has room again once it has deleted the unfinished file.
func TestAWriteErrorWithoutRoomIsAFullDisk(t *testing.T) {
	bin, script := "unrar", "#!/bin/sh\necho 'Write error in the file movie.bin' >&2\nexit 5\n"
	if runtime.GOOS == "windows" {
		bin, script = "unrar.bat", "@echo Write error in the file movie.bin 1>&2\r\n@exit /b 5\r\n"
	}
	bin = filepath.Join(t.TempDir(), bin)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	prev := freeSpace
	t.Cleanup(func() { freeSpace = prev })
	for during, full := range map[uint64]bool{0: true, 10 << 30: false} {
		looks := 0
		freeSpace = func(string) (uint64, bool) {
			if looks++; looks > 1 {
				return 10 << 30, true
			}
			return during, true
		}
		_, err := extractRarWith(bin, "set.rar", target{dir: t.TempDir()}, "")
		if err == nil || errors.Is(err, syscall.ENOSPC) != full {
			t.Errorf("with %d bytes free: %v, want a full disk %v", during, err, full)
		}
	}
}

// An UnRAR that cannot be started leaves the set to rardecode.
func TestARarSetUnpacksWhenUnrarDoesNotStart(t *testing.T) {
	withUnrar(t, filepath.Join(t.TempDir(), "no-such-unrar"))
	dir := t.TempDir()
	body := bytes.Repeat([]byte("0123456789abcdef"), 700)
	paths := extracttest.WriteRarSet(t, dir, "set", extracttest.RarSet(4096, extracttest.File{Name: "movie.bin", Body: body}))

	out, err := Run(context.Background(), Request{Path: paths[0]})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "set", "movie.bin")); err != nil || !bytes.Equal(got, body) {
		t.Fatalf("movie.bin came out as %d bytes, %v", len(got), err)
	}
	if len(out.Volumes) != len(paths) {
		t.Errorf("Volumes = %v, want the %d parts", out.Volumes, len(paths))
	}
}

func TestUnrarUnpacksAMultiVolumeSet(t *testing.T) {
	withUnrar(t, realUnrar(t))
	dir := t.TempDir()
	movie := bytes.Repeat([]byte("0123456789abcdef"), 700)
	paths := extracttest.WriteRarSet(t, dir, "Höllenfahrt", extracttest.RarSet(4096,
		extracttest.File{Name: "Höllenfahrt/Höllenfahrt.mkv", Body: movie},
		extracttest.File{Name: "Höllenfahrt/Sample/sample.mkv", Body: []byte("sample\n")},
	))

	out, err := Run(context.Background(), Request{Path: paths[0]})
	if err != nil {
		t.Fatal(err)
	}
	// The folder named after the set is taken off, as the built-in reader does.
	if got, err := os.ReadFile(filepath.Join(dir, "Höllenfahrt", "Höllenfahrt.mkv")); err != nil || !bytes.Equal(got, movie) {
		t.Fatalf("Höllenfahrt.mkv came out as %d bytes, %v", len(got), err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "Höllenfahrt", "Sample", "sample.mkv")); err != nil || string(got) != "sample\n" {
		t.Fatalf("Sample/sample.mkv = %q, %v", got, err)
	}
	if out.Files != 2 || len(out.Volumes) != len(paths) {
		t.Errorf("files %d and volumes %v, want 2 and the %d parts", out.Files, out.Volumes, len(paths))
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "Höllenfahrt", ".unrar-*")); len(left) != 0 {
		t.Errorf("UnRAR's own folder was left behind: %v", left)
	}
}

func TestUnrarOpensAnEncryptedArchiveWithThePasswordThatFits(t *testing.T) {
	withUnrar(t, realUnrar(t))
	dir, path := encryptedRar(t, "locked.rar", rarContentsEncrypted)

	if _, err := (Options{Passwords: []string{"wrong", rarPassword}}).Extract(path); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "locked", "small.txt")); err != nil || string(got) != rarBody {
		t.Fatalf("small.txt = %q, %v", got, err)
	}
}

func TestUnrarSaysAPasswordIsNeeded(t *testing.T) {
	withUnrar(t, realUnrar(t))
	dir, path := encryptedRar(t, "locked.rar", rarHeadersEncrypted)

	if _, err := Run(context.Background(), Request{Path: path}); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("err = %v, want ErrPasswordRequired", err)
	}
	if exists(filepath.Join(dir, "locked")) {
		t.Error("the attempt without the password left its folder behind")
	}
}

func TestUnrarNamesTheBrokenVolume(t *testing.T) {
	withUnrar(t, realUnrar(t))
	dir := t.TempDir()
	movie := bytes.Repeat([]byte("0123456789abcdef"), 700)
	vols := extracttest.RarSet(4096, extracttest.File{Name: "movie.bin", Body: movie})
	paths := extracttest.WriteRarSet(t, dir, "set", vols)
	if err := os.Remove(paths[1]); err != nil {
		t.Fatal(err)
	}

	_, err := Run(context.Background(), Request{Path: paths[0]})
	if !errors.Is(err, ErrPartMissing) && !errors.Is(err, ErrDamaged) {
		t.Fatalf("err = %v, want a missing or damaged part", err)
	}
	if exists(filepath.Join(dir, "set")) {
		t.Error("the failed extraction left its folder behind")
	}
}

// brokenRarSet is a set whose second volume is a leftover, which every reader
// calls damaged.
func brokenRarSet(t *testing.T) string {
	t.Helper()
	movie := bytes.Repeat([]byte("0123456789abcdef"), 700)
	vols := extracttest.RarSet(4096, extracttest.File{Name: "movie.bin", Body: movie})
	vols[1] = leftover(vols[1], 1024)
	return extracttest.WriteRarSet(t, t.TempDir(), "set", vols)[0]
}

func TestABrokenSetWithoutUnrarSaysTheBuiltInReaderHadIt(t *testing.T) {
	for name, bin := range map[string]string{
		"none installed":   "",
		"one that is gone": filepath.Join(t.TempDir(), "no-such-unrar"),
	} {
		t.Run(name, func(t *testing.T) {
			withUnrar(t, bin)
			_, err := Run(context.Background(), Request{Path: brokenRarSet(t)})
			if !errors.Is(err, ErrDamaged) || !errors.Is(err, ErrNoUnrar) {
				t.Errorf("err = %v, want a damaged set that says no UnRAR was there", err)
			}
			if PartOf(err) != "set.part2.rar" {
				t.Errorf("part %q, want set.part2.rar", PartOf(err))
			}
		})
	}
}

func TestABrokenSetUnrarReadDoesNotBlameAMissingUnrar(t *testing.T) {
	withUnrar(t, realUnrar(t))
	_, err := Run(context.Background(), Request{Path: brokenRarSet(t)})
	if err == nil {
		t.Fatal("a set with a leftover in the middle unpacked")
	}
	if errors.Is(err, ErrNoUnrar) {
		t.Errorf("err = %v, want no word of a missing UnRAR when UnRAR read the set", err)
	}
}

// Installing UnRAR does not bring a password or a lost volume back.
func TestOnlyADamagedOrUnreadableSetBlamesTheMissingUnrar(t *testing.T) {
	_, path := encryptedRar(t, "contents-encrypted.rar", rarContentsEncrypted)
	if _, err := Run(context.Background(), Request{Path: path}); errors.Is(err, ErrNoUnrar) {
		t.Errorf("a password failure says %v", err)
	}

	dir := t.TempDir()
	movie := bytes.Repeat([]byte("0123456789abcdef"), 700)
	paths := extracttest.WriteRarSet(t, dir, "set", extracttest.RarSet(4096, extracttest.File{Name: "movie.bin", Body: movie}))
	if err := os.Remove(paths[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), Request{Path: paths[0]}); !errors.Is(err, ErrPartMissing) || errors.Is(err, ErrNoUnrar) {
		t.Errorf("a missing volume says %v, want ErrPartMissing alone", err)
	}
}

func TestALinkUnrarRestoredIsNotPlaced(t *testing.T) {
	stage := filepath.Join(t.TempDir(), "stage")
	if err := os.MkdirAll(filepath.Join(stage, "Film"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "Film", "movie.mkv"), []byte("movie"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(stage, "Film", "up")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	dest := target{dir: filepath.Join(t.TempDir(), "Film"), root: "Film"}
	var res Result
	if err := placeStaged(stage, dest, &res); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dest.dir, "up")); err == nil {
		t.Fatal("the link was placed in the destination")
	}
	if got, err := os.ReadFile(filepath.Join(dest.dir, "movie.mkv")); err != nil || string(got) != "movie" {
		t.Fatalf("movie.mkv = %q, %v", got, err)
	}
	if res.Files != 1 {
		t.Errorf("Files = %d, want 1", res.Files)
	}
}

// UnRAR reads * and ? in an archive name as a mask, which would take in the
// neighbours of a nested "Who?.rar" as well.
func TestASetWhoseNameIsAMaskIsNotHandedToUnrar(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file name holds a ? here")
	}
	failing, err := exec.LookPath("false")
	if err != nil {
		t.Skip("no false to stand in for UnRAR")
	}
	withUnrar(t, failing)
	dir := t.TempDir()
	paths := extracttest.WriteRarSet(t, dir, "Who?", extracttest.RarSet(4096, extracttest.File{Name: "movie.bin", Body: []byte("movie")}))

	if _, err := Run(context.Background(), Request{Path: paths[0]}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "Who?", "movie.bin")); err != nil || string(got) != "movie" {
		t.Fatalf("movie.bin = %q, %v", got, err)
	}
}
