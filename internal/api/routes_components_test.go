package api

import (
	"slices"
	"strings"
	"testing"
)

func TestTheComponentsNameTheYggdrasilAndAgeTheBuildCarries(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	var got []map[string]string
	if code := getJSON(t, srv.URL+"/api/components/kit", &got); code != 200 {
		t.Fatalf("GET /api/components/kit = %d", code)
	}
	byName := map[string]map[string]string{}
	for _, c := range got {
		byName[c["name"]] = c
	}
	for _, name := range []string{"Yggdrasil", "age"} {
		c, ok := byName[name]
		if !ok {
			t.Errorf("%s is missing from %+v", name, got)
			continue
		}
		if !strings.HasPrefix(c["version"], "v") || c["repoUrl"] == "" {
			t.Errorf("%s = %+v, want the version from go.mod with its repository", name, c)
		}
	}
}

func TestTheComponentsCarryOnlyWhatTheInfoPageShows(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()

	var got []map[string]any
	if code := getJSON(t, srv.URL+"/api/components/kit", &got); code != 200 {
		t.Fatalf("GET /api/components/kit = %d", code)
	}
	for _, c := range got {
		var keys []string
		for k := range c {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if want := []string{"name", "repoUrl", "version"}; !slices.Equal(keys, want) {
			t.Errorf("%v carries %v, want %v", c["name"], keys, want)
		}
	}
}
