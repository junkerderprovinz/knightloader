package rapidgator

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator/rgtest"
)

func hexID(n int) string { return fmt.Sprintf("%032x", n) }

func addFile(srv *rgtest.Server, n int, name string, size int) string {
	srv.Add(hexID(n), rgtest.File{Name: name, Body: make([]byte, size)})
	return hexID(n)
}

func open(t *testing.T, srv *rgtest.Server, link string) []resolver.Listing {
	t.Helper()
	got, err := Folders{Client: NewClient(srv.URL, srv.Client())}.List(context.Background(), link, "")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAFolderLinkOfAnyDomainIsToldFromAFileLink(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"https://rapidgator.net/folder/7114133/Season1.html", true},
		{"http://www.rapidgator.net/folder/7114133/Season%201.html?page=2", true},
		{"https://rg.to/folder/7114133/Season1.html", true},
		{"https://rapidgator.asia/folder/7114133", true},
		{"https://rapidgator.net/file/" + fileID + "/a.rar.html", false},
		{"https://rapidgator.net/folder/", false},
		{"https://rapidgator.net/folder/Season1.html", false},
		{"https://1fichier.com/folder/7114133/Season1.html", false},
		{"ftp://rapidgator.net/folder/7114133/Season1.html", false},
	}
	for _, c := range cases {
		if got := (Folders{}).Match(c.in); got != c.want {
			t.Errorf("Match(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestAFolderOpensIntoItsFilesUnderItsOwnName(t *testing.T) {
	srv := rgtest.New(t)
	link := srv.AddFolder("7114133", rgtest.Folder{Name: "Isle of Dogs & Cats", Files: []string{
		addFile(srv, 1, "Isle of Dogs.part1.rar", 3<<10),
		addFile(srv, 2, "notes.html", 512),
	}})
	want := []resolver.Listing{
		{URL: "https://rapidgator.net/file/" + hexID(1), Name: "Isle of Dogs.part1.rar", Size: 3 << 10, Folder: "Isle of Dogs & Cats"},
		{URL: "https://rapidgator.net/file/" + hexID(2), Name: "notes.html", Size: 512, Folder: "Isle of Dogs & Cats"},
	}
	if got := open(t, srv, link); !reflect.DeepEqual(got, want) {
		t.Errorf("opened into %+v, want %+v", got, want)
	}
}

func TestAFileWithoutASizeDoesNotTakeTheNextOnes(t *testing.T) {
	srv := rgtest.New(t)
	link := srv.AddFolder("1", rgtest.Folder{Name: "a", Files: []string{addFile(srv, 1, "a.rar", 0), addFile(srv, 2, "b.rar", 1<<10)}})
	got := open(t, srv, link)
	if len(got) != 2 || got[0].Size != 0 || got[1].Size != 1<<10 {
		t.Errorf("opened into %+v, want a.rar without a size and b.rar with 1 KB", got)
	}
}

func TestEveryPageOfAFolderIsRead(t *testing.T) {
	srv := rgtest.New(t)
	srv.RowsPerPage(20)
	var files []string
	for n := range 45 {
		files = append(files, addFile(srv, n, fmt.Sprintf("part%02d.rar", n), 1<<10))
	}
	got := open(t, srv, srv.AddFolder("1", rgtest.Folder{Name: "parts", Files: files}))
	if len(got) != 45 {
		t.Fatalf("opened into %d files, want 45", len(got))
	}
	for n, l := range got {
		if want := fmt.Sprintf("part%02d.rar", n); l.Name != want {
			t.Errorf("file %d is %s, want %s", n, l.Name, want)
		}
	}
}

func TestALinkToALaterPageOpensTheWholeFolder(t *testing.T) {
	srv := rgtest.New(t)
	srv.RowsPerPage(1)
	link := srv.AddFolder("1", rgtest.Folder{Name: "a", Files: []string{addFile(srv, 1, "a.rar", 1<<10), addFile(srv, 2, "b.rar", 1<<10)}})
	if got := open(t, srv, link+"?page=2"); len(got) != 2 {
		t.Errorf("opened into %+v, want both files", got)
	}
}

func TestSubfoldersKeepTheirPlaceBelowTheOpenedFolder(t *testing.T) {
	srv := rgtest.New(t)
	srv.AddFolder("3", rgtest.Folder{Name: "Extras", Files: []string{addFile(srv, 3, "making of.mkv", 1<<10)}})
	srv.AddFolder("2", rgtest.Folder{Name: "Season 1", Files: []string{addFile(srv, 2, "e01.mkv", 1<<10)}, Folders: []string{"3"}})
	link := srv.AddFolder("1", rgtest.Folder{Name: "Show", Files: []string{addFile(srv, 1, "cover.jpg", 1<<10)}, Folders: []string{"2"}})
	got := map[string]string{}
	for _, l := range open(t, srv, link) {
		got[l.Name] = l.Folder
	}
	want := map[string]string{"cover.jpg": "Show", "e01.mkv": "Show/Season 1", "making of.mkv": "Show/Season 1/Extras"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files lie in %v, want %v", got, want)
	}
}

func TestFoldersThatHoldEachOtherAreOpenedOnce(t *testing.T) {
	srv := rgtest.New(t)
	srv.AddFolder("2", rgtest.Folder{Name: "b", Files: []string{addFile(srv, 2, "b.rar", 1<<10)}, Folders: []string{"1"}})
	link := srv.AddFolder("1", rgtest.Folder{Name: "a", Files: []string{addFile(srv, 1, "a.rar", 1<<10)}, Folders: []string{"2"}})
	if got := open(t, srv, link); len(got) != 2 {
		t.Errorf("opened into %+v, want each file once", got)
	}
}

func TestAFolderWithMoreFilesThanOneLinkStagesIsCutShort(t *testing.T) {
	srv := rgtest.New(t)
	srv.RowsPerPage(600)
	var files []string
	for n := range resolver.MaxListing + 500 {
		files = append(files, addFile(srv, n, fmt.Sprintf("%d.rar", n), 1))
	}
	link := srv.AddFolder("1", rgtest.Folder{Name: "a", Files: files})
	if got := open(t, srv, link); len(got) != resolver.MaxListing {
		t.Errorf("opened into %d files, want %d", len(got), resolver.MaxListing)
	}
}

func TestADeletedFolderIsGoneAndADeletedSubfolderIsLeftOut(t *testing.T) {
	srv := rgtest.New(t)
	folders := Folders{Client: NewClient(srv.URL, srv.Client())}
	if _, err := folders.List(context.Background(), "https://rapidgator.net/folder/9/old.html", ""); !hoster.IsGone(err) {
		t.Errorf("a deleted folder fails with %v, want gone", err)
	}
	link := srv.AddFolder("1", rgtest.Folder{Name: "a", Files: []string{addFile(srv, 1, "a.rar", 1<<10)}, Folders: []string{"9"}})
	if got := open(t, srv, link); len(got) != 1 {
		t.Errorf("opened into %+v, want the one file left", got)
	}
}

func TestAnEmptyFolderAndAFileLinkOpenIntoNothing(t *testing.T) {
	srv := rgtest.New(t)
	for _, link := range []string{
		srv.AddFolder("1", rgtest.Folder{Name: "empty"}),
		srv.Add(fileID, rgtest.File{Name: "a.rar", Body: []byte("a")}),
	} {
		if got := open(t, srv, link); len(got) != 0 {
			t.Errorf("%s opened into %+v, want nothing", link, got)
		}
	}
}
