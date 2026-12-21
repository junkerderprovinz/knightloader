package api

import (
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/startupcheck"
)

// Above these an idle instance is not idle any more.
const (
	idleCPUPercent = 50
	manyGoroutines = 2000
	manyOpenFiles  = 1000
)

// summaryTopCount is how many of the busiest functions the summary lists.
const summaryTopCount = 10

// diagFacts is what the summary is written from, gathered once for the
// bundle and its members alike.
type diagFacts struct {
	cpu     cpuReading
	system  diagSystem
	process diagProcess
	tools   diagTools
	state   diagState
	health  app.HealthReport
	startup *startupcheck.Report
	mask    pathMask
}

func gatherFacts(a *app.App, window time.Duration) diagFacts {
	f := diagFacts{cpu: measureCPU(window), mask: newPathMask(a.DataDir)}
	f.system = systemDiagnostics(f.cpu, f.mask)
	f.process = processDiagnostics(f.cpu)
	f.startup = a.StartupReport()
	f.tools = toolsDiagnostics(a, f.startup, f.mask)
	f.health = a.HealthReport()
	f.state = stateDiagnostics(a, f.health, f.mask)
	return f
}

// summaryText is summary.md: what a person pastes into the issue, short
// enough to read there and plain enough to need no file.
func (f diagFacts) summaryText() string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, "- "+format+"\n", a...) }
	sys, proc := f.system, f.process

	b.WriteString("## KnightLoader diagnostics\n\n")
	line("Version: %s, %s (%s, %s/%s)", buildinfo.Version, buildinfo.Deployment, proc.GoVersion, runtime.GOOS, runtime.GOARCH)
	line("Platform: %s", joinSet(sys.HostOS, sys.Distro, prefixed("kernel ", sys.Kernel)))
	line("Hardware: %d CPUs%s, %s memory, %s available", sys.CPUs, prefixed(", ", sys.CPUModel), bytesText(sys.MemTotalBytes), bytesText(sys.MemAvailableBytes))
	line("Container: %s", f.containerText())
	line("Uptime: %s", time.Duration(proc.UptimeSeconds*int64(time.Second)))
	line("CPU now, over %s: KnightLoader %s, its container %s, the whole host %s", f.cpu.Window, percentText(f.cpu.ProcessPercent), percentText(f.cpu.ContainerPercent), percentText(f.cpu.HostBusyPercent))
	line("Memory now: %s resident, Go heap %s, %s GC cycles", bytesText(proc.RSSBytes), bytesText(int64(proc.Runtime["/memory/classes/heap/objects:bytes"])), strconv.FormatFloat(proc.Runtime["/gc/cycles/total:gc-cycles"], 'f', 0, 64))
	line("Goroutines: %d, threads %d, open files %d, GOMAXPROCS %d", proc.Goroutines, proc.Threads, proc.OpenFiles, proc.GOMAXPROCS)
	line("Downloads: %s", f.downloadsText())
	line("Speed now: %s/s", bytesText(f.state.Speed.Now))
	line("Health: %s", f.healthText())
	line("Tools: %s", f.toolsText())
	line("Pairing: %s", f.pairingText())
	line("Fortress: %s", f.fortressText())
	line("Network discovery: %s", either(f.state.LAN.Running, "listening", "off"))

	b.WriteString("\n### Where the CPU time goes\n\n")
	if len(f.cpu.Top) == 0 {
		b.WriteString(strings.SplitN(cpuTopText(f.cpu), "\n", 2)[1])
	} else {
		b.WriteString("```\n")
		top := f.cpu
		top.Top = top.Top[:min(summaryTopCount, len(top.Top))]
		b.WriteString(cpuTopText(top))
		b.WriteString("```\n")
	}

	b.WriteString("\n### What looks wrong\n\n")
	wrong := f.wrongs()
	if len(wrong) == 0 {
		b.WriteString("Nothing stands out.\n")
	}
	for _, w := range wrong {
		b.WriteString("- " + w + "\n")
	}
	return b.String()
}

func (f diagFacts) containerText() string {
	cg := f.system.Cgroup
	if f.system.Container == "none" {
		return "none"
	}
	cpu := "no CPU limit"
	if cg.CPULimit > 0 {
		cpu = "CPU limit " + strconv.FormatFloat(cg.CPULimit, 'f', -1, 64)
	}
	mem := "no memory limit"
	if n, err := strconv.ParseInt(cg.MemoryMax, 10, 64); err == nil && n > 0 {
		mem = "memory limit " + bytesText(n)
	}
	return joinSet(f.system.Container, cpu, mem)
}

func (f diagFacts) downloadsText() string {
	d := f.state.Downloads
	out := fmt.Sprintf("%d running, %d waiting, %d paused, %d failed, %d in the collector", d.Running, d.Waiting, d.Paused, d.Failed, d.Collected)
	if d.Halted {
		out += ", the queue is stopped"
	}
	if d.Limit > 0 {
		out += ", limited to " + bytesText(d.Limit) + "/s"
	}
	return out
}

func (f diagFacts) healthText() string {
	var off []string
	for _, p := range f.health.Subsystems {
		if p.State == app.StateDegraded || p.State == app.StateFailed {
			off = append(off, p.ID+" "+string(p.State))
		}
	}
	if len(off) == 0 {
		return string(f.health.Status)
	}
	return string(f.health.Status) + ", " + strings.Join(off, ", ")
}

func (f diagFacts) toolsText() string {
	t := f.tools
	version := func(name string, tool diagTool) string {
		if !tool.Found {
			return name + " missing"
		}
		return joinSpace(name, tool.Version)
	}
	jd := "JDownloader not set up"
	switch {
	case t.JD.Unanswered:
		jd = "JDownloader did not answer"
	case t.JD.Reachable:
		jd = "JDownloader " + strconv.FormatInt(t.JD.Version, 10)
	case t.JD.Configured:
		jd = "JDownloader not reachable"
	}
	return joinSet(version("yt-dlp", t.Ytdlp), version("ffmpeg", t.FFmpeg), version("ffprobe", t.FFprobe), jd)
}

func (f diagFacts) pairingText() string {
	p := f.state.Pairing
	if !p.Active {
		return "off"
	}
	relay := "relay off"
	if p.RelayMode != settings.RelayModeOff {
		relay = "relay " + either(p.RelayConnected, "connected", "not connected")
	}
	return fmt.Sprintf("on, %s, %d instances, %d in reach, %d phones or browsers", relay, p.Members+p.Away, p.InReach, p.Apps)
}

func (f diagFacts) fortressText() string {
	fo := f.state.Fortress
	if !fo.Joined {
		return "not joined"
	}
	return fmt.Sprintf("joined, %d members, %d online", fo.Members, fo.Online)
}

// wrongs are the readings that stand out, each as a sentence.
func (f diagFacts) wrongs() []string {
	var out []string
	if p := f.cpu.ProcessPercent; p != nil && *p >= idleCPUPercent && f.state.Downloads.Running == 0 {
		out = append(out, fmt.Sprintf("KnightLoader used %s CPU while no download ran.", percentText(p)))
	}
	if p := f.cpu.HostBusyPercent; p != nil && *p >= 90 {
		out = append(out, fmt.Sprintf("The host's CPUs were %s busy.", percentText(p)))
	}
	if n := f.process.Goroutines; n >= manyGoroutines {
		out = append(out, fmt.Sprintf("%d goroutines run, far more than an idle instance needs.", n))
	}
	if n := f.process.OpenFiles; n >= manyOpenFiles {
		out = append(out, fmt.Sprintf("%d files are open.", n))
	}
	if limit, err := strconv.ParseInt(f.system.Cgroup.MemoryMax, 10, 64); err == nil && limit > 0 {
		if used, err := strconv.ParseInt(f.system.Cgroup.MemoryCurrent, 10, 64); err == nil && used*10 >= limit*9 {
			out = append(out, fmt.Sprintf("The container uses %s of its %s memory limit.", bytesText(used), bytesText(limit)))
		}
	}
	if n, _ := strconv.ParseInt(f.system.Cgroup.CPUStat["nr_throttled"], 10, 64); n > 0 {
		out = append(out, fmt.Sprintf("The CPU limit held the container back %d times.", n))
	}
	for _, p := range f.health.Subsystems {
		if p.State == app.StateDegraded || p.State == app.StateFailed {
			out = append(out, fmt.Sprintf("The %s part is %s%s.", p.ID, p.State, prefixed(": ", strings.TrimSuffix(p.Detail, "."))))
		}
	}
	if f.startup != nil {
		for _, c := range f.startup.Checks {
			if c.Verdict == startupcheck.VerdictFail {
				out = append(out, fmt.Sprintf("The start check %s failed: %s", c.ID, joinSet(c.Code, f.mask.apply(c.Detail), f.mask.apply(c.Err))))
			}
		}
	}
	if !f.tools.Ytdlp.Found {
		out = append(out, "yt-dlp was not found.")
	}
	if t := f.tools.JD; t.Configured && !t.Reachable {
		out = append(out, "JDownloader is set up but does not answer.")
	}
	if p := f.state.Pairing; p.Active && p.RelayMode != settings.RelayModeOff && !p.RelayConnected {
		out = append(out, "The pairing is on, but the relay is not connected.")
	}
	for _, v := range f.state.Volumes {
		if v.Known && v.Total > 0 && v.Free*100 < v.Total {
			out = append(out, fmt.Sprintf("The %s folder has %s of %s left.", v.Role, bytesText(int64(v.Free)), bytesText(int64(v.Total))))
		}
	}
	for _, m := range f.system.Mounts {
		if m.Error == errMountSilent.Error() {
			out = append(out, fmt.Sprintf("The filesystem at %s did not answer.", m.Path))
		}
	}
	if f.cpu.ProfileErr != "" {
		out = append(out, "No CPU profile: "+f.cpu.ProfileErr)
	}
	return out
}

func percentText(p *float64) string {
	if p == nil {
		return "unknown"
	}
	return strconv.FormatFloat(*p, 'f', 1, 64) + " %"
}

func bytesText(n int64) string {
	if n <= 0 {
		return "unknown"
	}
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return strconv.FormatFloat(float64(n)/float64(div), 'f', 1, 64) + " " + "KMGTPE"[exp:exp+1] + "iB"
}

func either(on bool, yes, no string) string {
	if on {
		return yes
	}
	return no
}

func prefixed(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

// joinSet joins the parts that are not empty with commas.
func joinSet(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

func joinSpace(parts ...string) string {
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// serveDiagnosticsSummary answers with summary.md alone, over a shorter CPU
// window, for the copy button beside the download.
func serveDiagnosticsSummary(a *app.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f := gatherFacts(a, diagSummaryWindow)
		writeJSON(w, map[string]string{"summary": f.summaryText()})
	}
}
