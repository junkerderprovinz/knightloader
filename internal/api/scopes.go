package api

// What each route lets an API token do. A browser session, a sibling on the
// relay and an instance with no password hold every right; only a token is
// narrowed, so that the key typed into Sonarr can add and read without being
// able to read the accounts or change the password.
//
// The table names every guarded route but forwardPattern, and a test fails
// for a route missing from it, so a new route cannot be reached with a token
// until somebody has decided which right it needs. Until then it needs admin.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/core"
)

// forwardPattern hands a call on to a peer. It needs no right of its own: the
// peer takes the call on this instance's full token, so the handler holds a
// token to what the forwarded call would need here (Registry.scopeOfCall).
const forwardPattern = "/api/instances/{name}/{rest...}"

// folderRoutes are the routes whose body can pick the folder downloads go to.
// Where files land on the host is configuration, so a body that picks one
// needs admin, whatever the route needs otherwise.
var folderRoutes = map[string]bool{
	"POST /api/links":         true,
	"POST /api/tasks/options": true,
}

// routeScopes is the right each guarded route needs, keyed by its pattern.
// Read shows what the instance is doing and has done, add puts new work in,
// control acts on the work that is there, and admin is everything that shows
// or changes configuration and secrets.
var routeScopes = map[string]apitoken.Scope{
	"GET /api/accounts":           apitoken.ScopeAdmin,
	"POST /api/accounts":          apitoken.ScopeAdmin,
	"GET /api/accounts/catalogue": apitoken.ScopeAdmin,
	"GET /api/accounts/paused":    apitoken.ScopeRead,
	"POST /api/accounts/enabled":  apitoken.ScopeAdmin,
	"POST /api/accounts/label":    apitoken.ScopeAdmin,
	"POST /api/accounts/test":     apitoken.ScopeAdmin,
	"POST /api/accounts/verify":   apitoken.ScopeAdmin,

	"POST /api/activity/{kind}/abort": apitoken.ScopeControl,

	// A client reads the look to match it, and the phone app edits the
	// palette. The seven fields are cosmetic, less than control already does
	// to the queue.
	"GET /api/appearance":  apitoken.ScopeRead,
	"POST /api/appearance": apitoken.ScopeControl,

	"GET /api/browser-extension.xpi":     apitoken.ScopeRead,
	"GET /api/browser-extension.zip":     apitoken.ScopeRead,
	"GET /api/browser-extension/version": apitoken.ScopeRead,

	"GET /api/captcha":                   apitoken.ScopeRead,
	"POST /api/captcha/refresh":          apitoken.ScopeControl,
	"POST /api/captcha/{id}/answer":      apitoken.ScopeControl,
	"POST /api/captcha/{id}/skip":        apitoken.ScopeControl,
	"GET /api/captcha/{id}/widget":       apitoken.ScopeRead,
	"GET /api/captcha/phone":             apitoken.ScopeRead,
	"GET /api/captcha/{id}/widget/phone": apitoken.ScopeRead,
	// They answer and skip nothing. Like a read of the list, which counts as
	// watching, they only say whether this viewer holds the solvers back.
	"POST /api/captcha/{id}/unanswerable":         apitoken.ScopeRead,
	"DELETE /api/captcha/{id}/unanswerable":       apitoken.ScopeRead,
	"POST /api/captcha/{id}/unanswerable/phone":   apitoken.ScopeRead,
	"DELETE /api/captcha/{id}/unanswerable/phone": apitoken.ScopeRead,
	// A test captcha can go to the paid captcha accounts, which bill it.
	"POST /api/captcha/test": apitoken.ScopeAdmin,

	// A category is a name a token may add links under; nothing of its
	// folders comes with it.
	"GET /api/categories": apitoken.ScopeRead,

	"GET /api/cleanup/{class}":             apitoken.ScopeRead,
	"POST /api/cleanup/{class}":            apitoken.ScopeControl,
	"DELETE /api/collector/filtered":       apitoken.ScopeControl,
	"GET /api/collector/filtered":          apitoken.ScopeRead,
	"POST /api/collector/filtered/restore": apitoken.ScopeControl,
	"DELETE /api/collector/skipped":        apitoken.ScopeControl,
	"GET /api/collector/skipped":           apitoken.ScopeRead,

	// A clipboard watcher only adds links; stopping another device's watch
	// changes how work arrives.
	"GET /api/clipboard-watchers":            apitoken.ScopeRead,
	"PUT /api/clipboard-watchers/{id}":       apitoken.ScopeAdd,
	"DELETE /api/clipboard-watchers/{id}":    apitoken.ScopeAdd,
	"POST /api/clipboard-watchers/{id}/stop": apitoken.ScopeControl,

	"DELETE /api/connect":                           apitoken.ScopeAdmin,
	"DELETE /api/connect/dropped-instances":         apitoken.ScopeAdmin,
	"DELETE /api/connect/apps/{id}":                 apitoken.ScopeAdmin,
	"DELETE /api/connect/members/{id}":              apitoken.ScopeAdmin,
	"POST /api/connect/devices/{id}/approve":        apitoken.ScopeAdmin,
	"POST /api/connect/devices/{id}/refuse":         apitoken.ScopeAdmin,
	"GET /api/connect":                              apitoken.ScopeAdmin,
	"POST /api/connect/activate":                    apitoken.ScopeAdmin,
	"POST /api/connect/join":                        apitoken.ScopeAdmin,
	"POST /api/connect/reveal":                      apitoken.ScopeAdmin,
	"POST /api/connect/members/{id}/window":         apitoken.ScopeAdmin,
	"POST /api/connect/members/{id}/window/{key}":   apitoken.ScopeAdmin,
	"DELETE /api/connect/members/{id}/window/{key}": apitoken.ScopeAdmin,
	"GET " + remotePeerPath:                         apitoken.ScopeAdmin,
	"POST " + remotePeerPath:                        apitoken.ScopeAdmin,
	"POST /api/connections/import":                  apitoken.ScopeAdmin,
	"POST /api/connections/test":                    apitoken.ScopeAdmin,

	"POST /api/containers":       apitoken.ScopeAdd,
	"POST /api/containers/phone": apitoken.ScopeAdd,

	// The log names hosts, folders and addresses, and the bundle carries the
	// settings.
	"GET /api/diagnostics":               apitoken.ScopeAdmin,
	"GET /api/diagnostics/bundle":        apitoken.ScopeAdmin,
	"GET /api/diagnostics/log":           apitoken.ScopeAdmin,
	"GET /api/diagnostics/logfile":       apitoken.ScopeAdmin,
	"GET /api/diagnostics/logfile/{gen}": apitoken.ScopeAdmin,
	"POST /api/diagnostics/startup":      apitoken.ScopeAdmin,
	"GET /api/diagnostics/task/{id}":     apitoken.ScopeAdmin,
	"GET /api/diskspace":                 apitoken.ScopeRead,
	// Where files land on the host, which only admin may pick.
	"GET /api/download-folders": apitoken.ScopeAdmin,

	// An event program is code this instance runs, as a script is.
	"GET /api/eventprograms":              apitoken.ScopeAdmin,
	"GET /api/eventprograms/placeholders": apitoken.ScopeAdmin,

	"GET /api/eventtargets":              apitoken.ScopeAdmin,
	"GET /api/eventtargets/placeholders": apitoken.ScopeAdmin,
	"POST /api/eventtargets/test":        apitoken.ScopeAdmin,

	"GET /api/extract":                    apitoken.ScopeRead,
	"POST /api/extract/start":             apitoken.ScopeControl,
	"POST /api/extract/{id}/abort":        apitoken.ScopeControl,
	"GET /api/features":                   apitoken.ScopeAdmin,
	"PUT /api/features/{id}":              apitoken.ScopeAdmin,
	"POST /api/cnl/takeover":              apitoken.ScopeAdmin,
	"POST /api/cnl/release":               apitoken.ScopeAdmin,
	"GET /api/feeds":                      apitoken.ScopeAdmin,
	"POST /api/feeds/test":                apitoken.ScopeAdmin,
	"POST /api/feeds/resolve":             apitoken.ScopeAdmin,
	"GET /api/feeds/opml":                 apitoken.ScopeAdmin,
	"POST /api/feeds/opml":                apitoken.ScopeAdmin,
	"GET /api/feeds/subscriptions":        apitoken.ScopeAdmin,
	"PUT /api/feeds/subscriptions":        apitoken.ScopeAdmin,
	"GET /api/fileowner":                  apitoken.ScopeAdmin,
	"POST /api/fileowner/check":           apitoken.ScopeAdmin,
	"GET /api/folders":                    apitoken.ScopeAdmin,
	"POST /api/folders":                   apitoken.ScopeAdmin,
	"GET /api/group/apps":                 apitoken.ScopeRead,
	"GET /api/group/roster":               apitoken.ScopeAdmin,
	"GET /api/health/detail":              apitoken.ScopeRead,
	"GET /api/help":                       apitoken.ScopeRead,
	"DELETE /api/history":                 apitoken.ScopeControl,
	"GET /api/history":                    apitoken.ScopeRead,
	"GET /api/hosterauth/hosts":           apitoken.ScopeAdmin,
	"GET /api/hosterauth/logins":          apitoken.ScopeAdmin,
	"POST /api/hosterauth/logins":         apitoken.ScopeAdmin,
	"POST /api/hosterauth/logins/enabled": apitoken.ScopeAdmin,
	"POST /api/hosterauth/logins/remove":  apitoken.ScopeAdmin,
	"GET /api/hosters/icon":               apitoken.ScopeRead,
	"GET /api/hosters/icons":              apitoken.ScopeRead,
	"GET /api/hostheaders":                apitoken.ScopeAdmin,
	"POST /api/hostheaders":               apitoken.ScopeAdmin,
	"DELETE /api/hostheaders/{id}":        apitoken.ScopeAdmin,

	// Calling off a countdown is a queue verb; checking or running the command
	// shows and executes configuration.
	"GET /api/idle-action":         apitoken.ScopeRead,
	"GET /api/idle-action/actions": apitoken.ScopeAdmin,
	"POST /api/idle-action/cancel": apitoken.ScopeControl,
	"POST /api/idle-action/check":  apitoken.ScopeAdmin,
	"POST /api/idle-action/run":    apitoken.ScopeAdmin,

	// Update now replaces the programs the downloads run on.
	"GET /api/components/update":             apitoken.ScopeAdmin,
	"POST /api/components/update":            apitoken.ScopeAdmin,
	"GET /api/components/kit":                apitoken.ScopeAdmin,
	"GET /api/components/qbittorrent":        apitoken.ScopeAdmin,
	"POST /api/components/qbittorrent/start": apitoken.ScopeAdmin,

	// A JDownloader import reads a folder on this machine and writes
	// accounts, rules and settings.
	"POST /api/jdimport/apply": apitoken.ScopeAdmin,
	"POST /api/jdimport/read":  apitoken.ScopeAdmin,

	// Listing the peers is what a client needs to show their downloads.
	"GET /api/instances": apitoken.ScopeRead,

	"POST /api/links": apitoken.ScopeAdd,

	"GET /api/fortress":                           apitoken.ScopeAdmin,
	"POST /api/fortress/join":                     apitoken.ScopeAdmin,
	"POST /api/fortress/phrase/show":              apitoken.ScopeAdmin,
	"POST /api/fortress/phrase":                   apitoken.ScopeAdmin,
	"PUT /api/fortress/device":                    apitoken.ScopeAdmin,
	"PUT /api/fortress/permissions":               apitoken.ScopeAdmin,
	"DELETE /api/fortress":                        apitoken.ScopeAdmin,
	"POST /api/fortress/step-out":                 apitoken.ScopeAdmin,
	"POST /api/fortress/rejoin":                   apitoken.ScopeAdmin,
	"POST /api/fortress/open/{id}":                apitoken.ScopeAdmin,
	"GET /api/fortress/members/{id}/status":       apitoken.ScopeAdmin,
	"DELETE /api/fortress/members/{id}":           apitoken.ScopeAdmin,
	"GET /api/group/peer/moved":                   apitoken.ScopeAdmin,
	"GET /api/afterdownload":                      apitoken.ScopeAdmin,
	"GET /api/afterdownload/engines/{id}/targets": apitoken.ScopeAdmin,
	"POST /api/afterdownload/jobs":                apitoken.ScopeAdmin,
	"GET /api/mediahooks":                         apitoken.ScopeAdmin,
	"POST /api/mediahooks":                        apitoken.ScopeAdmin,
	"DELETE /api/mediahooks/{id}":                 apitoken.ScopeAdmin,
	"POST /api/mediahooks/{id}/test":              apitoken.ScopeAdmin,
	"GET /api/mediatools":                         apitoken.ScopeAdmin,
	"GET /api/mediatools/ytdlp/latest":            apitoken.ScopeAdmin,
	"POST /api/mediatools/ytdlp/update":           apitoken.ScopeAdmin,
	"GET /api/metrics":                            apitoken.ScopeRead,

	// Setting a client up issues a token, as POST /api/tokens does.
	"GET /api/mcp":                 apitoken.ScopeAdmin,
	"POST /api/mcp/clients":        apitoken.ScopeAdmin,
	"DELETE /api/mcp/clients/{id}": apitoken.ScopeAdmin,

	"GET /api/options": apitoken.ScopeAdmin,

	// The listing names who watches what, and the rows carry tokens.
	"GET /api/playback":                    apitoken.ScopeAdmin,
	"POST /api/playback/servers":           apitoken.ScopeAdmin,
	"DELETE /api/playback/servers/{id}":    apitoken.ScopeAdmin,
	"POST /api/playback/servers/{id}/test": apitoken.ScopeAdmin,

	// Setting the limits changes less than halting the queue does.
	"GET /api/queue":            apitoken.ScopeRead,
	"POST /api/queue":           apitoken.ScopeControl,
	"GET /api/queue/counters":   apitoken.ScopeRead,
	"POST /api/queue/enabled":   apitoken.ScopeControl,
	"POST /api/queue/force":     apitoken.ScopeControl,
	"GET /api/queue/limits":     apitoken.ScopeRead,
	"PUT /api/queue/limits":     apitoken.ScopeControl,
	"POST /api/queue/move":      apitoken.ScopeControl,
	"GET /api/queue/priorities": apitoken.ScopeRead,
	"POST /api/queue/priority":  apitoken.ScopeControl,
	"GET /api/queue/stop":       apitoken.ScopeRead,
	"POST /api/queue/stop":      apitoken.ScopeControl,

	"GET /api/reconnect":           apitoken.ScopeAdmin,
	"POST /api/reconnect":          apitoken.ScopeAdmin,
	"POST /api/reconnect/import":   apitoken.ScopeAdmin,
	"GET /api/reconnect/router":    apitoken.ScopeAdmin,
	"GET /api/relay/config":        apitoken.ScopeAdmin,
	"PUT /api/relay/config":        apitoken.ScopeAdmin,
	"GET /api/remote-access":       apitoken.ScopeRead,
	"GET /api/resolvers/priority":  apitoken.ScopeAdmin,
	"POST /api/resolvers/priority": apitoken.ScopeAdmin,
	"GET /api/rules/grammar":       apitoken.ScopeAdmin,
	"POST /api/rules/preview":      apitoken.ScopeAdmin,

	// The timetable is configuration; setting it aside for a while is a queue
	// verb, like halting the queue.
	"GET /api/schedule":            apitoken.ScopeAdmin,
	"PUT /api/schedule":            apitoken.ScopeAdmin,
	"DELETE /api/schedule/suspend": apitoken.ScopeControl,
	"PUT /api/schedule/suspend":    apitoken.ScopeControl,

	// A script is code this instance runs, running one included.
	"GET /api/scripts":           apitoken.ScopeAdmin,
	"POST /api/scripts":          apitoken.ScopeAdmin,
	"GET /api/scripts/triggers":  apitoken.ScopeAdmin,
	"DELETE /api/scripts/{id}":   apitoken.ScopeAdmin,
	"PUT /api/scripts/{id}":      apitoken.ScopeAdmin,
	"POST /api/scripts/{id}/run": apitoken.ScopeAdmin,

	"GET /api/selftest":         apitoken.ScopeAdmin,
	"POST /api/selftest":        apitoken.ScopeAdmin,
	"GET /api/selftest/request": apitoken.ScopeAdmin,

	"GET /api/settings":          apitoken.ScopeAdmin,
	"PATCH /api/settings":        apitoken.ScopeAdmin,
	"PUT /api/settings":          apitoken.ScopeAdmin,
	"GET /api/settings/defaults": apitoken.ScopeAdmin,

	"GET /api/sitelogins":                apitoken.ScopeAdmin,
	"GET /api/sitelogins/handover":       apitoken.ScopeAdmin,
	"POST /api/sitelogins/{id}/add":      apitoken.ScopeAdmin,
	"POST /api/sitelogins/{id}/begin":    apitoken.ScopeAdmin,
	"POST /api/sitelogins/{id}/check":    apitoken.ScopeAdmin,
	"POST /api/sitelogins/{id}/handover": apitoken.ScopeAdmin,
	"POST /api/sitelogins/{id}/remove":   apitoken.ScopeAdmin,
	"GET /api/signinbrowser":             apitoken.ScopeAdmin,
	"GET /api/signinbrowser/stream":      apitoken.ScopeAdmin,
	"POST /api/signinbrowser/close":      apitoken.ScopeAdmin,
	"POST /api/signinbrowser/{id}/open":  apitoken.ScopeAdmin,

	"GET /api/stats/speed":        apitoken.ScopeRead,
	"GET /api/stats/speed/day":    apitoken.ScopeRead,
	"GET /api/stats/torrents":     apitoken.ScopeRead,
	"GET /api/stats/volume":       apitoken.ScopeRead,
	"GET /api/stats/volume/usage": apitoken.ScopeRead,

	"POST /api/system/backup":         apitoken.ScopeAdmin,
	"PUT /api/system/backup-password": apitoken.ScopeAdmin,
	"GET /api/system/backups":         apitoken.ScopeAdmin,
	"GET /api/system/backups/{name}":  apitoken.ScopeAdmin,
	"GET /api/system/about":           apitoken.ScopeRead,
	"GET /api/system/deployment":      apitoken.ScopeAdmin,
	"GET /api/system/maintenance":     apitoken.ScopeAdmin,
	"POST /api/system/maintenance":    apitoken.ScopeAdmin,
	"POST /api/system/quit":           apitoken.ScopeAdmin,
	"POST /api/system/restart":        apitoken.ScopeAdmin,
	"POST /api/system/restore":        apitoken.ScopeAdmin,
	"POST /api/system/restore/check":  apitoken.ScopeAdmin,
	"GET /api/system/update-check":    apitoken.ScopeAdmin,
	"GET /api/system/update-install":  apitoken.ScopeAdmin,
	"POST /api/system/update-install": apitoken.ScopeAdmin,
	"POST /api/system/update-restart": apitoken.ScopeAdmin,

	// Asking which backends could take a selection, or what removing it with
	// its files would erase, changes nothing, POST or not. Streaming a
	// finished file is reading what was downloaded.
	"GET /api/tasks":                     apitoken.ScopeRead,
	"POST /api/tasks/backends":           apitoken.ScopeRead,
	"POST /api/tasks/delete":             apitoken.ScopeControl,
	"POST /api/tasks/disk-weight":        apitoken.ScopeRead,
	"POST /api/tasks/enabled":            apitoken.ScopeControl,
	"POST /api/tasks/force":              apitoken.ScopeControl,
	"POST /api/tasks/category":           apitoken.ScopeControl,
	"POST /api/tasks/hold":               apitoken.ScopeControl,
	"POST /api/tasks/move":               apitoken.ScopeControl,
	"POST /api/tasks/options":            apitoken.ScopeControl,
	"POST /api/tasks/package":            apitoken.ScopeControl,
	"POST /api/tasks/package/rename":     apitoken.ScopeControl,
	"POST /api/tasks/pause":              apitoken.ScopeControl,
	"POST /api/tasks/priority":           apitoken.ScopeControl,
	"POST /api/tasks/recheck":            apitoken.ScopeControl,
	"POST /api/tasks/reorder":            apitoken.ScopeControl,
	"POST /api/tasks/restart":            apitoken.ScopeControl,
	"POST /api/tasks/resume":             apitoken.ScopeControl,
	"POST /api/tasks/seeding/start":      apitoken.ScopeControl,
	"POST /api/tasks/seeding/stop":       apitoken.ScopeControl,
	"POST /api/tasks/start":              apitoken.ScopeControl,
	"POST /api/tasks/undo-delete":        apitoken.ScopeControl,
	"DELETE /api/tasks/{id}":             apitoken.ScopeControl,
	"POST /api/tasks/{id}/conflict":      apitoken.ScopeControl,
	"GET /api/tasks/{id}/file":           apitoken.ScopeRead,
	"POST /api/tasks/{id}/pause":         apitoken.ScopeControl,
	"GET /api/tasks/{id}/pieces":         apitoken.ScopeRead,
	"POST /api/tasks/{id}/play":          apitoken.ScopeRead,
	"GET /api/tasks/{id}/range":          apitoken.ScopeRead,
	"POST /api/tasks/{id}/resume":        apitoken.ScopeControl,
	"GET /api/tasks/{id}/torrent-files":  apitoken.ScopeRead,
	"POST /api/tasks/{id}/torrent-files": apitoken.ScopeControl,
	"GET /api/tasks/watch":               apitoken.ScopeRead,

	"GET /api/system/access": apitoken.ScopeAdmin,

	"GET /api/key":          apitoken.ScopeAdmin,
	"PUT /api/key/password": apitoken.ScopeAdmin,
	"POST /api/key/codes":   apitoken.ScopeAdmin,

	// Parsing a .torrent is the first half of adding one.
	"POST /api/torrents":                  apitoken.ScopeAdd,
	"POST /api/torrents/parse":            apitoken.ScopeAdd,
	"POST /api/torrents/parse/phone":      apitoken.ScopeAdd,
	"POST /api/torrents/portmap":          apitoken.ScopeAdmin,
	"POST /api/torrents/qbittorrent/test": apitoken.ScopeAdmin,
	// The log names the trackers somebody is a member of.
	"POST /api/torrents/crossseed/test": apitoken.ScopeAdmin,
	"GET /api/torrents/crossseed/log":   apitoken.ScopeAdmin,
	// The interfaces to tie torrents to and how the tracker list named in the
	// settings was fetched, both part of the Torrents settings page.
	"GET /api/torrents/interfaces": apitoken.ScopeAdmin,
	"GET /api/torrents/trackers":   apitoken.ScopeAdmin,

	// The logins of the Usenet servers are credentials like the accounts'.
	"GET /api/usenet/servers":         apitoken.ScopeAdmin,
	"POST /api/usenet/servers":        apitoken.ScopeAdmin,
	"DELETE /api/usenet/servers/{id}": apitoken.ScopeAdmin,
	"POST /api/usenet/servers/test":   apitoken.ScopeAdmin,
	// The indexers' keys likewise. A search spends the indexers' daily
	// allowance and exists to add what it finds, so it needs add.
	"GET /api/usenet/indexers":         apitoken.ScopeAdmin,
	"POST /api/usenet/indexers":        apitoken.ScopeAdmin,
	"DELETE /api/usenet/indexers/{id}": apitoken.ScopeAdmin,
	"POST /api/usenet/indexers/test":   apitoken.ScopeAdmin,
	"GET /api/usenet/search":           apitoken.ScopeAdd,
	"POST /api/usenet/search/add":      apitoken.ScopeAdd,

	"GET /api/vpn":                            apitoken.ScopeAdmin,
	"POST /api/vpn/{id}/connect":              apitoken.ScopeAdmin,
	"POST /api/vpn/disconnect":                apitoken.ScopeAdmin,
	"POST /api/vpn/{id}/configs":              apitoken.ScopeAdmin,
	"PUT /api/vpn/{id}/configs/{config}":      apitoken.ScopeAdmin,
	"POST /api/vpn/{id}/configs/{config}/use": apitoken.ScopeAdmin,
	"DELETE /api/vpn/{id}/configs/{config}":   apitoken.ScopeAdmin,
	"PUT /api/vpn/routes":                     apitoken.ScopeAdmin,
	"DELETE /api/vpn/{id}":                    apitoken.ScopeAdmin,

	// Layout only: the buckets the instance keeps for itself are refused
	// whatever the scope (serverBuckets).
	"GET /api/uistate": apitoken.ScopeRead,
	"PUT /api/uistate": apitoken.ScopeAdmin,
	// The saved views alone are a list's own business, as halting it is.
	"GET /api/uistate/views": apitoken.ScopeRead,
	"PUT /api/uistate/views": apitoken.ScopeControl,
	"GET /api/ws":            apitoken.ScopeRead,

	"GET /api/ytdlp/conversions": apitoken.ScopeAdd,
	"GET /api/ytdlp/formats":     apitoken.ScopeAdmin,
	"GET /api/ytdlp/link":        apitoken.ScopeAdd,
	"GET /api/ytdlp/preset":      apitoken.ScopeAdmin,
	"POST /api/ytdlp/preset":     apitoken.ScopeAdmin,
}

// sabnzbdScopes is the right each operation of the SABnzbd bridge needs. The
// bridge is one open route that checks its own ?apikey=, so the operation is
// read from the mode, and "delete" stands for mode=queue or mode=history with
// name=delete. The bridge answers an operation missing here as not
// implemented, so one added to its switch alone is served to nobody.
var sabnzbdScopes = map[string]apitoken.Scope{
	"version":    apitoken.ScopeRead,
	"get_config": apitoken.ScopeRead,
	"queue":      apitoken.ScopeRead,
	"history":    apitoken.ScopeRead,
	"addfile":    apitoken.ScopeAdd,
	"addurl":     apitoken.ScopeAdd,
	"delete":     apitoken.ScopeControl,
}

// qbittorrentScopes is sabnzbdScopes for the qBittorrent bridge, keyed by the
// call below /api/v2/. The login and the logout concern only the caller's own
// session and need no right. A call missing here is answered as one
// qBittorrent does not have.
var qbittorrentScopes = map[string]apitoken.Scope{
	"app/version":         apitoken.ScopeRead,
	"app/webapiVersion":   apitoken.ScopeRead,
	"app/buildInfo":       apitoken.ScopeRead,
	"app/preferences":     apitoken.ScopeRead,
	"torrents/info":       apitoken.ScopeRead,
	"torrents/properties": apitoken.ScopeRead,
	"torrents/files":      apitoken.ScopeRead,
	"torrents/categories": apitoken.ScopeRead,
	"sync/maindata":       apitoken.ScopeRead,
	"transfer/info":       apitoken.ScopeRead,

	// Sonarr makes its category when it tests the connection, and sets the
	// share limits right after an add when the indexer asks for them. A
	// category made here has a name and no folder, and the limits are only
	// reported back, both as torrents/add takes them.
	"torrents/add":            apitoken.ScopeAdd,
	"torrents/createCategory": apitoken.ScopeAdd,
	"torrents/setShareLimits": apitoken.ScopeAdd,

	"torrents/delete":        apitoken.ScopeControl,
	"torrents/pause":         apitoken.ScopeControl,
	"torrents/stop":          apitoken.ScopeControl,
	"torrents/resume":        apitoken.ScopeControl,
	"torrents/start":         apitoken.ScopeControl,
	"torrents/topPrio":       apitoken.ScopeControl,
	"torrents/setForceStart": apitoken.ScopeControl,
	"torrents/setCategory":   apitoken.ScopeControl,
}

// qbittorrentAddMay are the control calls a token with add may still make, in
// the part Sonarr's own round needs. After every add it resumes the torrent,
// which takes a stopped add out of the collector and leaves the rest alone,
// and after an import it deletes the torrent, which is then only forgotten.
// Resuming a paused download and deleting an unfinished one stay refused.
var qbittorrentAddMay = map[string]bool{
	"torrents/resume": true,
	"torrents/start":  true,
	"torrents/delete": true,
}

// scopeFor is the scope the table gives a route pattern, or admin for one the
// table does not name.
func scopeFor(pattern string) apitoken.Scope {
	if s, ok := routeScopes[pattern]; ok {
		return s
	}
	return apitoken.ScopeAdmin
}

// callScope is the scope a call to pattern with body needs.
func callScope(pattern string, body []byte) apitoken.Scope {
	if folderRoutes[pattern] && picksFolder(body) {
		return apitoken.ScopeAdmin
	}
	return scopeFor(pattern)
}

// picksFolder reports whether body names a destination folder. It decodes the
// way decodeJSON does, which reads the first value and ignores what follows,
// so no body reads one way here and another in the handler.
func picksFolder(body []byte) bool {
	var b struct {
		Dir *string `json:"dir"`
	}
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&b); err != nil {
		return false
	}
	return b.Dir != nil && strings.TrimSpace(*b.Dir) != ""
}

// tokenKeyType marks a request that the guard let in on an API token. It is a
// context value set after the token was checked, never a header a client could
// send.
type tokenKeyType struct{}

var tokenKey tokenKeyType

// tokenOf returns the token a request was let in with, if it was a token.
func tokenOf(r *http.Request) (apitoken.Token, bool) {
	tok, ok := r.Context().Value(tokenKey).(apitoken.Token)
	return tok, ok
}

func withToken(r *http.Request, tok apitoken.Token) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), tokenKey, tok))
}

// requireScope refuses a request let in on a token that lacks what the call to
// pattern needs. Anything else the guard let in holds every right.
func requireScope(pattern string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, ok := tokenOf(r)
		if !ok {
			next(w, r)
			return
		}
		var b []byte
		if folderRoutes[pattern] {
			var err error
			if b, err = io.ReadAll(http.MaxBytesReader(w, io.NopCloser(body(r)), maxJSONBody)); err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
					return
				}
				http.Error(w, "could not read the request body", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
		}
		if need := callScope(pattern, b); !tok.Has(need) {
			refuseScope(w, need)
			return
		}
		next(w, r)
	}
}

// someTokenHolds reports whether one of tokens carries every scope in scopes,
// which is what a module row asks before telling the owner to make one.
func someTokenHolds(tokens []apitoken.Token, scopes ...apitoken.Scope) bool {
	return slices.ContainsFunc(tokens, func(t apitoken.Token) bool {
		for _, s := range scopes {
			if !t.Has(s) {
				return false
			}
		}
		return true
	})
}

// narrowToken reports whether r was let in on a token that may not administer,
// which is who a route hands only the redacted form of what the settings hide.
func narrowToken(r *http.Request) bool {
	tok, ok := tokenOf(r)
	return ok && !tok.Has(apitoken.ScopeAdmin)
}

// seesCredentials reports whether r may be answered with the credentials a
// task or a peer carries. A token that may not administer and a member of the
// group get them redacted.
func seesCredentials(r *http.Request) bool {
	return !narrowToken(r) && !fromGroup(r)
}

// shownTasks is tasks as the caller of r may see them.
func shownTasks(r *http.Request, tasks []*core.Task) []*core.Task {
	if seesCredentials(r) {
		return tasks
	}
	out := make([]*core.Task, len(tasks))
	for i, t := range tasks {
		c := t.WithoutCredentials()
		out[i] = &c
	}
	return out
}

// refuseScope answers 403 naming the right the token is missing, so whoever
// set the token up knows which one to add.
func refuseScope(w http.ResponseWriter, s apitoken.Scope) {
	writeRefusal(w, http.StatusForbidden, "tokenScope", scopeRefusal(s), map[string]string{"scope": string(s)})
}

func scopeRefusal(s apitoken.Scope) string {
	return fmt.Sprintf("this API token does not have the %q right", s)
}
