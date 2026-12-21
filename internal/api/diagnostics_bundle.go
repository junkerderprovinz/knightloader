package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/logring"
)

// diagLogCap bounds the log member, which zips to a fraction of it.
const diagLogCap = 1 << 20

// diagFile is one member of the bundle.
type diagFile struct {
	Name string
	Data []byte
}

// diagManifest is manifest.json. The first thing it says is that the bundle
// is redacted: without that a support bundle looks like a backup, and
// somebody will try to restore from one.
type diagManifest struct {
	Product   string         `json:"product"`
	Version   string         `json:"version"`
	CreatedAt string         `json:"createdAt"`
	Redacted  bool           `json:"redacted"`
	RemovedOn []string       `json:"removedOnPurpose"`
	MCP       *diagMCP       `json:"mcp,omitempty"`
	Notes     []string       `json:"notes"`
	Files     []diagFileNote `json:"files"`
}

// diagFileNote is one line of the manifest's table of contents.
type diagFileNote struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

// diagMCP is what the bundle says about the MCP server: how many clients it
// has and when one last called, never their names or tokens.
type diagMCP struct {
	Clients             int   `json:"clients"`
	LockedOut           int   `json:"lockedOut"`
	LastCallAt          int64 `json:"lastCallAt,omitempty"`
	Tools               int   `json:"tools"`
	APITokens           int   `json:"apiTokens"`
	TokensWithoutClient int   `json:"tokensWithoutClient"`
}

// diagAbout says in one sentence what each member holds.
var diagAbout = map[string]string{
	"summary.md":     "A short summary to paste into a GitHub issue, with what looks wrong.",
	"manifest.json":  "What this file is, what was left out and what each member holds.",
	"system.json":    "The operating system, kernel, processor, memory, container limits, network interfaces and mounts with their free space.",
	"process.json":   "The process: uptime, CPU time, threads, open files, memory, Go runtime and GC figures, build and the names of the environment variables.",
	"cpu.pprof":      "A CPU profile of the process, for go tool pprof.",
	"cpu-top.txt":    "The functions the CPU profile found busiest.",
	"goroutines.txt": "Every goroutine with its stack, grouped and counted.",
	"heap.txt":       "Where the live memory was allocated.",
	"tools.json":     "The yt-dlp, ffmpeg, ffprobe, Deno, UnRAR, JDownloader and Java versions, the libraries and how the start checks found each program.",
	"state.json":     "Pairing, relay, fortress, network discovery, the timetable, the downloads and their speed, and whether each account works.",
	"startup.json":   "The start checks as they were taken when the process started.",
	"settings.json":  "The settings with every secret removed.",
	"storage.json":   "The size of the database and the settings file, and whether the log is kept on disk.",
	"ownership.json": "Who this instance writes files as and who owns each folder it writes into.",
	"log.txt":        "The recent log of this process, scrubbed.",
}

// buildBundle gathers every member in the order the manifest lists them.
func buildBundle(a *app.App) []diagFile {
	var files []diagFile
	add := func(name string, v any) {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			// A runtime figure that is not a number is the one way here.
			b = []byte(err.Error())
		}
		files = append(files, diagFile{Name: name, Data: b})
	}
	text := func(name, body string) {
		files = append(files, diagFile{Name: name, Data: []byte(body)})
	}

	// The profile goes first, so it watches the process at rest rather than
	// the bundle being put together.
	facts := gatherFacts(a, diagCPUWindow)
	add("system.json", facts.system)
	add("process.json", facts.process)
	files = append(files, diagFile{Name: "cpu.pprof", Data: facts.cpu.Profile})
	text("cpu-top.txt", cpuTopText(facts.cpu))
	text("goroutines.txt", pprofText("goroutine"))
	text("heap.txt", pprofText("heap"))
	add("tools.json", facts.tools)
	add("state.json", facts.state)
	add("startup.json", facts.startup)

	// Through the same redaction as GET /api/diagnostics, so the two cannot
	// disagree about what counts as a secret.
	d := buildDiagnostics(a)
	add("settings.json", map[string]any{"settings": d.Settings, "archivePasswordCount": d.ArchivePasswordCount})
	add("storage.json", map[string]any{
		"storeBytes": d.StoreBytes, "storeReclaimableBytes": d.StoreReclaimableBytes,
		"settingsBytes": d.SettingsBytes, "settingsPresent": d.SettingsPresent, "logFile": d.LogFile,
	})
	add("ownership.json", map[string]any{"ownership": d.Ownership, "folders": d.OwnedFolders})

	logText := facts.mask.apply(core.RedactText(strings.Join(logring.Lines(), "\n") + "\n"))
	if len(logText) > diagLogCap {
		logText = "[older output dropped]\n" + logText[len(logText)-diagLogCap:]
	}
	text("log.txt", logText)

	body := files
	files = []diagFile{{Name: "summary.md", Data: []byte(facts.summaryText())}}
	add("manifest.json", diagManifestOf(a, append([]diagFile{{Name: "summary.md"}, {Name: "manifest.json"}}, body...)))
	return append(files, body...)
}

// diagManifestOf is manifest.json for a bundle of members.
func diagManifestOf(a *app.App, members []diagFile) diagManifest {
	removed := []string{
		"the login password and its hash, passkeys and sessions",
		"API tokens",
		"hoster and debrid passwords, API keys and account names",
		"cookies and the values of header profiles",
		"the router, proxy, qBittorrent, VPN and archive passwords",
		"addresses, bodies and scripts that may carry a token, and the sign-in part of every address in the log",
		"the pairing and fortress phrases, member keys and names",
		"the values of environment variables, KL_APP_KEY among them",
		"the data folder and the home folder, masked as <data> and ~",
	}
	var mcp *diagMCP
	if !a.MCPClients.Empty() {
		removed = append(removed, "MCP clients, their tokens and what each called (only counts are included)")
		mcp = mcpDiagnostics(a)
	}
	notes := make([]diagFileNote, 0, len(members))
	for _, f := range members {
		notes = append(notes, diagFileNote{Name: f.Name, About: diagAbout[f.Name]})
	}
	return diagManifest{
		Product:   "KnightLoader",
		Version:   buildinfo.Version,
		CreatedAt: time.Now().Format(time.RFC3339),
		Redacted:  true,
		RemovedOn: removed,
		MCP:       mcp,
		Notes: []string{
			"This is a support bundle, not a backup. Do not restore from it.",
			"log.txt holds this process's recent output. After a restart it starts empty; the log file under Settings, Health & diagnostics keeps older runs when it is switched on.",
		},
		Files: notes,
	}
}

func mcpDiagnostics(a *app.App) *diagMCP {
	tokens := a.APITokens.List()
	held := map[string]bool{}
	for _, t := range tokens {
		held[t.ID] = true
	}
	d := &diagMCP{Tools: len(mcpToolDefs(a)), APITokens: len(tokens)}
	for _, c := range a.MCPClients.List() {
		d.Clients++
		if !held[c.TokenID] {
			d.LockedOut++
		}
		delete(held, c.TokenID)
		if c.LastCall != nil && c.LastCall.Unix() > d.LastCallAt {
			d.LastCallAt = c.LastCall.Unix()
		}
	}
	d.TokensWithoutClient = len(held)
	return d
}

// serveDiagnosticsBundle answers with the bundle as a zip, summary.md first.
func serveDiagnosticsBundle(a *app.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		now := time.Now()
		for _, f := range buildBundle(a) {
			fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: now})
			if err == nil {
				_, err = fw.Write(f.Data)
			}
			if err != nil {
				log.Printf("diagnostics: writing %s into the bundle failed: %v", f.Name, err)
				http.Error(w, "the bundle could not be written", http.StatusInternalServerError)
				return
			}
		}
		if err := zw.Close(); err != nil {
			http.Error(w, "the bundle could not be written", http.StatusInternalServerError)
			return
		}
		name := "knightloader-diagnostics-" + now.UTC().Format("20060102T150405Z") + ".zip"
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	}
}
