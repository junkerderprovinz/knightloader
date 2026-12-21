package api

import (
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/relay"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/mediatools"
	"github.com/junkerderprovinz/knightloader/internal/startupcheck"
)

// diagProbeTimeout bounds the question to JDownloader, which a dead sidecar
// can leave unanswered for half a minute.
var diagProbeTimeout = 3 * time.Second

// diagLibraries are the modules that do KnightLoader's work, as tools.json
// names them.
var diagLibraries = []string{
	"github.com/GopeedLab/gopeed",
	"github.com/junkerderprovinz/parleyport",
	"modernc.org/sqlite",
	"github.com/modelcontextprotocol/go-sdk",
	"golang.zx2c4.com/wireguard",
	"gvisor.dev/gvisor",
}

// diagTools is tools.json.
type diagTools struct {
	Ytdlp      diagTool `json:"ytdlp"`
	FFmpeg     diagTool `json:"ffmpeg"`
	FFprobe    diagTool `json:"ffprobe"`
	Deno       diagTool `json:"deno"`
	Unrar      diagTool `json:"unrar"`
	JSRuntimes string   `json:"jsRuntimes,omitempty"`
	// Managed is the yt-dlp KnightLoader fetched itself, when there is one.
	Managed *mediatools.ManagedRecord `json:"managed,omitempty"`
	JD      diagJD                    `json:"jd"`
	// Libraries are the modules in libraries as path@version, the fork's own
	// version where KnightLoader links one.
	Libraries []string `json:"libraries"`
	// StartChecks are the rows of the start checks about a program.
	StartChecks []diagStartCheck `json:"startChecks"`
}

type diagTool struct {
	Found   bool   `json:"found"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	Source  string `json:"source,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// diagJD is the JDownloader sidecar and the Java it runs on.
type diagJD struct {
	Configured  bool   `json:"configured"`
	Reachable   bool   `json:"reachable"`
	Version     int64  `json:"version,omitempty"`
	Detail      string `json:"detail,omitempty"`
	Setup       string `json:"setup,omitempty"`
	Java        string `json:"java,omitempty"`
	JavaUpdate  string `json:"javaUpdate,omitempty"`
	UpdateWaits bool   `json:"updateWaits,omitempty"`
	// Unanswered says JD took longer than diagProbeTimeout.
	Unanswered bool `json:"unanswered,omitempty"`
}

type diagStartCheck struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Detail  string `json:"detail,omitempty"`
}

// toolChecks are the start checks that look at a program.
var toolChecks = []string{
	startupcheck.IDJava, startupcheck.IDYtdlp, startupcheck.IDFfmpeg, startupcheck.IDFfprobe, startupcheck.IDDeno,
}

func toolsDiagnostics(a *app.App, startup *startupcheck.Report, mask pathMask) diagTools {
	m := a.MediaTools()
	tool := func(t mediatools.Tool) diagTool {
		return diagTool{Found: t.Found, Path: mask.apply(t.Path), Version: t.Version, Source: string(t.Source), Detail: mask.apply(core.RedactText(t.Detail))}
	}
	out := diagTools{
		Ytdlp: tool(m.Ytdlp), FFmpeg: tool(m.FFmpeg), FFprobe: tool(m.FFprobe), Deno: tool(m.Deno), Unrar: tool(m.Unrar),
		JSRuntimes: m.JSRuntimes, Managed: m.Managed,
		JD:          jdDiagnostics(a, mask),
		Libraries:   linkedLibraries(),
		StartChecks: []diagStartCheck{},
	}
	if startup != nil {
		for _, c := range startup.Checks {
			if slices.Contains(toolChecks, c.ID) {
				out.StartChecks = append(out.StartChecks, diagStartCheck{ID: c.ID, Verdict: string(c.Verdict), Detail: mask.apply(c.Detail)})
			}
		}
	}
	return out
}

func jdDiagnostics(a *app.App, mask pathMask) diagJD {
	answer := make(chan app.JDStatus, 1)
	go func() { answer <- a.JDStatus() }()
	var st app.JDStatus
	select {
	case st = <-answer:
	case <-time.After(diagProbeTimeout):
		return diagJD{Configured: true, Unanswered: true}
	}
	out := diagJD{
		Configured: st.Configured, Reachable: st.Reachable, Version: st.Version,
		Detail: mask.apply(core.RedactText(st.Detail)), Setup: st.Setup,
		JavaUpdate: st.RuntimeUpdate, UpdateWaits: st.UpdateWaits,
	}
	if st.Runtime != nil {
		out.Java = strings.TrimSpace(st.Runtime.Vendor + " " + st.Runtime.Version)
	}
	return out
}

func linkedLibraries() []string {
	out := []string{}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return out
	}
	for _, d := range info.Deps {
		if !slices.Contains(diagLibraries, d.Path) {
			continue
		}
		if d.Replace != nil {
			d = d.Replace
		}
		out = append(out, d.Path+"@"+d.Version)
	}
	return out
}

// diagState is state.json: how the parts that run on their own stand.
type diagState struct {
	LAN       diagLAN       `json:"lan"`
	Pairing   diagPairing   `json:"pairing"`
	Fortress  diagFortress  `json:"fortress"`
	Schedule  diagSchedule  `json:"schedule"`
	Downloads diagDownloads `json:"downloads"`
	// Parts are the rows of Settings, Health & diagnostics.
	Parts     []app.Subsystem       `json:"parts"`
	Volumes   []diagVolume          `json:"volumes"`
	Speed     diagSpeed             `json:"speed"`
	Transfers []app.TransferReading `json:"transfers"`
	// Accounts are the debrid and hoster accounts and HosterLogins the
	// logins JDownloader signs in with, by service alone.
	Accounts     []diagAccount     `json:"accounts"`
	HosterLogins []diagHosterLogin `json:"hosterLogins"`
}

// diagLAN is the multicast service the group finds its members on this
// network through.
type diagLAN struct {
	Running    bool `json:"running"`
	Announces  bool `json:"announces"`
	Neighbours int  `json:"neighbours"`
}

// diagPairing counts the group's members and says how the relay stands. The
// members' names and keys stay out, and so does the relay's address, which
// for a relay of one's own can carry a token.
type diagPairing struct {
	Active         bool   `json:"active"`
	RelayMode      string `json:"relayMode"`
	OwnRelay       bool   `json:"ownRelay"`
	RelayConnected bool   `json:"relayConnected"`
	RelayServed    bool   `json:"relayServed"`
	RelayClients   int    `json:"relayClients"`
	Members        int    `json:"members"`
	InReach        int    `json:"inReach"`
	Apps           int    `json:"apps"`
	AppsConnected  int    `json:"appsConnected"`
	Away           int    `json:"away"`
	Behind         int    `json:"behind"`
	Pending        int    `json:"pending"`
	Awaiting       bool   `json:"awaiting"`
}

type diagFortress struct {
	Joined        bool `json:"joined"`
	Members       int  `json:"members"`
	Online        int  `json:"online"`
	PhraseChanged bool `json:"phraseChanged"`
	RemovedHere   bool `json:"removedHere"`
	Left          int  `json:"left"`
}

type diagSchedule struct {
	Rows      int        `json:"rows"`
	Throttled bool       `json:"throttled"`
	Quiet     bool       `json:"quiet"`
	Paused    bool       `json:"paused"`
	Next      *time.Time `json:"next,omitempty"`
	Suspended bool       `json:"suspended"`
}

type diagDownloads struct {
	app.TaskCounts
	Halted bool  `json:"halted"`
	Quiet  bool  `json:"quiet"`
	Limit  int64 `json:"limit"`
}

// diagVolume is a download folder's room, by its role and without the path.
type diagVolume struct {
	Role   string `json:"role"`
	Exists bool   `json:"exists"`
	Known  bool   `json:"known"`
	Free   uint64 `json:"free"`
	Total  uint64 `json:"total"`
	Tasks  int    `json:"tasks"`
}

type diagSpeed struct {
	Now            int64      `json:"now"`
	Recent         []int64    `json:"recent"`
	Hour           []int64    `json:"hour"`
	RecentUp       []int64    `json:"recentUp"`
	HourUp         []int64    `json:"hourUp"`
	RecordingSince *time.Time `json:"recordingSince,omitempty"`
}

// diagAccount is one account without its name, its label or any secret.
type diagAccount struct {
	Service    string `json:"service"`
	Group      string `json:"group,omitempty"`
	Enabled    bool   `json:"enabled"`
	Configured bool   `json:"configured"`
	FromEnv    bool   `json:"fromEnv"`
	Working    bool   `json:"working"`
	Detail     string `json:"detail,omitempty"`
	Hosts      int    `json:"hosts"`
	Tier       string `json:"tier"`
	Paused     int    `json:"paused"`
}

type diagHosterLogin struct {
	Host    string `json:"host"`
	Enabled bool   `json:"enabled"`
	Status  string `json:"status"`
	Code    string `json:"code,omitempty"`
}

func stateDiagnostics(a *app.App, health app.HealthReport, mask pathMask) diagState {
	out := diagState{
		Parts:        health.Subsystems,
		Volumes:      []diagVolume{},
		Transfers:    a.TransferReadings(),
		Accounts:     []diagAccount{},
		HosterLogins: []diagHosterLogin{},
	}
	for i, p := range out.Parts {
		out.Parts[i].Detail = mask.apply(core.RedactText(p.Detail))
	}

	if svc := a.Discovery(); svc != nil {
		out.LAN = diagLAN{Running: true, Announces: networkAddress() != "", Neighbours: len(svc.Members())}
	}
	out.Pairing = pairingDiagnostics(a)
	out.Fortress = fortressDiagnostics(a)

	sched := a.ScheduleState()
	out.Schedule = diagSchedule{
		Rows: len(sched.Entries), Throttled: sched.State.Limit > 0, Quiet: sched.State.Quiet,
		Paused: sched.State.Paused, Next: sched.Next, Suspended: sched.Suspended,
	}
	q := a.Queue()
	out.Downloads = diagDownloads{TaskCounts: health.Tasks, Halted: q.Halted, Quiet: q.Quiet, Limit: q.Limit}
	for _, v := range health.Volumes {
		out.Volumes = append(out.Volumes, diagVolume{Role: v.Role, Exists: v.Exists, Known: v.Known, Free: v.Free, Total: v.Total, Tasks: v.Tasks})
	}

	speed := a.SpeedHistory()
	out.Speed = diagSpeed{
		Now: a.SpeedNow(), Recent: speed.Recent, Hour: speed.Hour,
		RecentUp: speed.RecentUp, HourUp: speed.HourUp, RecordingSince: speed.RecordingSince,
	}

	for _, acc := range a.AccountStates() {
		row := diagAccount{
			Service: acc.Service, Enabled: acc.Enabled, Configured: acc.Configured, FromEnv: acc.FromEnv,
			Working: acc.OK, Detail: mask.apply(core.RedactText(acc.Detail)), Hosts: acc.Hosts, Tier: acc.Tier,
			Paused: len(acc.Paused),
		}
		if svc, ok := accounts.Lookup(acc.Service); ok {
			row.Group = string(svc.Group)
		}
		out.Accounts = append(out.Accounts, row)
	}
	for _, l := range a.HosterLogins() {
		out.HosterLogins = append(out.HosterLogins, diagHosterLogin{Host: l.Host, Enabled: l.Enabled, Status: string(l.Status), Code: l.Code})
	}
	return out
}

func pairingDiagnostics(a *app.App) diagPairing {
	cfg := a.Settings.Get()
	v := viewOf(a)
	out := diagPairing{
		Active:         groupSecret(a) != nil,
		RelayMode:      cfg.RelayModeOf(),
		OwnRelay:       strings.TrimSpace(cfg.RelayURL) != "" && cfg.RelayURL != relay.DefaultURL,
		RelayConnected: a.Federation.RelayConnected(),
		RelayServed:    cfg.RelayServe,
		Members:        len(v.members),
		Apps:           len(v.apps),
		Away:           len(v.away),
		Behind:         len(v.behind),
		Pending:        len(v.pending),
		Awaiting:       v.awaiting,
	}
	if srv, ok := servedRelays.Load(a); ok && cfg.RelayServe {
		out.RelayClients = srv.(*relay.Server).Len()
	}
	for _, m := range v.members {
		if m.Direct || m.Relay {
			out.InReach++
		}
	}
	for _, p := range v.apps {
		if p.Connected {
			out.AppsConnected++
		}
	}
	return out
}

func fortressDiagnostics(a *app.App) diagFortress {
	f := fortressViewOf(a)
	out := diagFortress{
		Joined: f.Joined, Members: len(f.Members), PhraseChanged: f.PhraseChanged,
		RemovedHere: f.RemovedHere, Left: len(f.Left),
	}
	for _, m := range f.Members {
		if m.Online {
			out.Online++
		}
	}
	return out
}
