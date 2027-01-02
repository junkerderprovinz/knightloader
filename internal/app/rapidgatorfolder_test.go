package app

import (
	"maps"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator/rgtest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

func TestARapidgatorFolderOpensWhoeverDownloadsItsFiles(t *testing.T) {
	for _, service := range []string{"a debrid service", "a free download"} {
		t.Run(service, func(t *testing.T) {
			srv := rgtest.New(t)
			a := newCrawlApp(t, false)
			handRapidgator(a, srv, make(handedLinks, 1))
			if service == "a debrid service" {
				a.Registry.Register(debrid.Resolver{ServiceID: "zevera", Prio: 43, Hosts: map[string]bool{"rapidgator.net": true}})
			}
			const cover, episode = "0001234422b3e37d648ea406d833c1d6", "0001234422b3e37d648ea406d833c1d7"
			srv.Add(cover, rgtest.File{Name: "cover.jpg", Body: make([]byte, 1024)})
			srv.Add(episode, rgtest.File{Name: "e01.mkv", Body: make([]byte, 2048)})
			srv.AddFolder("2", rgtest.Folder{Name: "Season 1", Files: []string{episode}})
			link := srv.AddFolder("1", rgtest.Folder{Name: "Show", Files: []string{cover}, Folders: []string{"2"}})

			got := map[string]string{}
			for _, row := range staged(t, a, a.AddLinks([]string{link}, ""), 2) {
				got[row.URL] = taskState(a, row.ID).Package
			}
			want := map[string]string{
				"https://rapidgator.net/file/" + cover:   "Show",
				"https://rapidgator.net/file/" + episode: "Show - Season 1",
			}
			if !maps.Equal(got, want) {
				t.Errorf("staged %v, want %v", got, want)
			}
		})
	}
}

func TestARapidgatorFolderThatDoesNotOpenIsNotSavedAsAWebPage(t *testing.T) {
	a := newCrawlApp(t, false)
	handRapidgator(a, rgtest.New(t), make(handedLinks, 1))
	const link = "https://rapidgator.net/folder/9/deleted.html"
	staged(t, a, a.AddLinks([]string{link}, ""), 1)
	if got := chainIDs(a, link); slices.Contains(got, "direct") || slices.Contains(got, "http") {
		t.Errorf("chain = %v, a plain GET would save the folder's page", got)
	}
}

func TestYtdlpIsNotAskedAboutARapidgatorFolder(t *testing.T) {
	a, b := playlistApp(t, ytdlp.Playlist{})
	srv := rgtest.New(t)
	handRapidgator(a, srv, make(handedLinks, 1))
	const file = "0001234422b3e37d648ea406d833c1d6"
	srv.Add(file, rgtest.File{Name: "a.rar", Body: make([]byte, 1024)})
	staged(t, a, a.AddLinks([]string{srv.AddFolder("1", rgtest.Folder{Name: "a", Files: []string{file}})}, ""), 1)
	if got := b.listings(); len(got) != 0 {
		t.Errorf("yt-dlp was asked about %v", got)
	}
}
