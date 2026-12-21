package api

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/diskspace"
	"github.com/junkerderprovinz/knightloader/internal/hostos"
)

// procDir and cgroupDir are where Linux tells a process about itself and its
// container.
const (
	procDir   = "/proc"
	cgroupDir = "/sys/fs/cgroup"
)

// diagMountWait bounds the free-space probe of one mount: a network share
// whose server is gone can hold statfs for minutes, and a stuck host is often
// why the bundle is being written.
const diagMountWait = 2 * time.Second

// diagMountCap bounds the mount list on a host that mounts a share per user.
const diagMountCap = 200

// pseudoFS are the filesystems that hold no data anyone downloads to.
var pseudoFS = []string{
	"autofs", "binfmt_misc", "bpf", "cgroup", "cgroup2", "configfs", "debugfs", "devpts",
	"devtmpfs", "fusectl", "hugetlbfs", "mqueue", "nsfs", "proc", "pstore", "securityfs",
	"sysfs", "tracefs",
}

type diagSystem struct {
	OS                string          `json:"os"`
	Arch              string          `json:"arch"`
	Deployment        string          `json:"deployment"`
	HostOS            string          `json:"hostOs,omitempty"`
	Distro            string          `json:"distro,omitempty"`
	Kernel            string          `json:"kernel,omitempty"`
	CPUModel          string          `json:"cpuModel,omitempty"`
	CPUs              int             `json:"cpus"`
	MemTotalBytes     int64           `json:"memTotalBytes,omitempty"`
	MemAvailableBytes int64           `json:"memAvailableBytes,omitempty"`
	SwapTotalBytes    int64           `json:"swapTotalBytes,omitempty"`
	SwapFreeBytes     int64           `json:"swapFreeBytes,omitempty"`
	HostCPUBusyNow    *float64        `json:"hostCpuBusyPercentNow,omitempty"`
	ContainerCPUNow   *float64        `json:"containerCpuPercentNow,omitempty"`
	Container         string          `json:"container"`
	Cgroup            diagCgroup      `json:"cgroup"`
	Interfaces        []diagInterface `json:"interfaces"`
	Mounts            []diagMount     `json:"mounts"`
}

// diagCgroup holds the container's limits as the kernel words them, "max"
// for none.
type diagCgroup struct {
	Version       int               `json:"version,omitempty"`
	CPULimit      float64           `json:"cpuLimit"`
	CPUMax        string            `json:"cpuMax,omitempty"`
	MemoryMax     string            `json:"memoryMax,omitempty"`
	MemoryHigh    string            `json:"memoryHigh,omitempty"`
	MemoryCurrent string            `json:"memoryCurrent,omitempty"`
	PidsMax       string            `json:"pidsMax,omitempty"`
	PidsCurrent   string            `json:"pidsCurrent,omitempty"`
	CPUStat       map[string]string `json:"cpuStat,omitempty"`
}

type diagInterface struct {
	Name      string   `json:"name"`
	Up        bool     `json:"up"`
	MTU       int      `json:"mtu"`
	Addresses []string `json:"addresses"`
}

type diagMount struct {
	Path       string `json:"path"`
	FSType     string `json:"fsType,omitempty"`
	TotalBytes uint64 `json:"totalBytes,omitempty"`
	FreeBytes  uint64 `json:"freeBytes,omitempty"`
	// Error says why the room is missing, such as a share that did not
	// answer in time.
	Error string `json:"error,omitempty"`
}

func systemDiagnostics(cpu cpuReading, mask pathMask) diagSystem {
	out := diagSystem{
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		Deployment:      buildinfo.Deployment,
		HostOS:          hostos.Name(buildinfo.Deployment),
		Distro:          osRelease(),
		Kernel:          readTrimmed(filepath.Join(procDir, "sys", "kernel", "osrelease")),
		CPUs:            runtime.NumCPU(),
		HostCPUBusyNow:  cpu.HostBusyPercent,
		ContainerCPUNow: cpu.ContainerPercent,
		Container:       containerRuntime(),
		Cgroup:          cgroupDiagnostics(cpu.CPULimit),
		Interfaces:      interfaceDiagnostics(),
		Mounts:          mountDiagnostics(mask),
	}
	out.CPUModel, out.CPUs = cpuModel(out.CPUs)
	mem := meminfo()
	out.MemTotalBytes, out.MemAvailableBytes = mem["MemTotal"], mem["MemAvailable"]
	out.SwapTotalBytes, out.SwapFreeBytes = mem["SwapTotal"], mem["SwapFree"]
	return out
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// osRelease is the pretty name of the system the binary runs on: the image's
// own inside a container.
func osRelease() string {
	for _, line := range strings.Split(readTrimmed("/etc/os-release"), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// cpuModel names the processor and counts the CPUs /proc/cpuinfo lists,
// falling back to fallback where it lists none.
func cpuModel(fallback int) (string, int) {
	model, n := "", 0
	for _, line := range strings.Split(readTrimmed(filepath.Join(procDir, "cpuinfo")), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "processor":
			n++
		case "model name", "Hardware", "Model":
			if model == "" {
				model = strings.TrimSpace(value)
			}
		}
	}
	if n == 0 {
		n = fallback
	}
	return model, n
}

// meminfo reads /proc/meminfo in bytes.
func meminfo() map[string]int64 {
	out := map[string]int64{}
	for _, line := range strings.Split(readTrimmed(filepath.Join(procDir, "meminfo")), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(value)
		if len(f) == 0 {
			continue
		}
		if n, err := strconv.ParseInt(f[0], 10, 64); err == nil {
			out[key] = n << 10
		}
	}
	return out
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// containerRuntime is docker, podman or kubernetes, or none outside a
// container.
func containerRuntime() string {
	switch {
	case fileExists("/.dockerenv"):
		return "docker"
	case fileExists("/run/.containerenv"):
		return "podman"
	case strings.Contains(readTrimmed(filepath.Join(procDir, "self", "cgroup")), "kubepods"):
		return "kubernetes"
	}
	return "none"
}

func cgroupDiagnostics(limit float64) diagCgroup {
	out := diagCgroup{CPULimit: limit}
	read := func(name string) string { return readTrimmed(filepath.Join(cgroupDir, name)) }
	if fileExists(filepath.Join(cgroupDir, "cgroup.controllers")) {
		out.Version = 2
		out.CPUMax, out.MemoryMax, out.MemoryHigh = read("cpu.max"), read("memory.max"), read("memory.high")
		out.MemoryCurrent, out.PidsMax, out.PidsCurrent = read("memory.current"), read("pids.max"), read("pids.current")
		if stat := read("cpu.stat"); stat != "" {
			out.CPUStat = map[string]string{}
			for _, line := range strings.Split(stat, "\n") {
				if k, v, ok := strings.Cut(line, " "); ok {
					out.CPUStat[k] = v
				}
			}
		}
		return out
	}
	if quota := read("cpu/cpu.cfs_quota_us"); quota != "" {
		out.Version = 1
		out.CPUMax = quota + " " + read("cpu/cpu.cfs_period_us")
		out.MemoryMax, out.MemoryCurrent = read("memory/memory.limit_in_bytes"), read("memory/memory.usage_in_bytes")
		out.PidsMax, out.PidsCurrent = read("pids/pids.max"), read("pids/pids.current")
	}
	return out
}

// hostCPU is the kernel's CPU counters: the whole machine's busy and total
// ticks, the container's CPU time and how many CPUs it may use.
type hostCPU struct {
	busy, total uint64
	cgroupUsec  uint64
	cpuLimit    float64
}

func readHostCPU() hostCPU {
	var c hostCPU
	hostCPUs := 0
	if b, err := os.ReadFile(filepath.Join(procDir, "stat")); err == nil {
		c.busy, c.total, hostCPUs = parseStat(string(b))
	}
	c.cgroupUsec, c.cpuLimit = readCgroupCPU(hostCPUs)
	return c
}

// parseStat reads the busy and total ticks from the first line of
// /proc/stat and counts the CPUs below it.
func parseStat(stat string) (busy, total uint64, cpus int) {
	lines := strings.Split(stat, "\n")
	for _, l := range lines[1:] {
		if strings.HasPrefix(l, "cpu") {
			cpus++
		}
	}
	f := strings.Fields(lines[0])
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, cpus
	}
	var idle uint64
	for i, s := range f[1:min(len(f), 9)] {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, 0, cpus
		}
		total += v
		// idle and iowait
		if i == 3 || i == 4 {
			idle += v
		}
	}
	return total - idle, total, cpus
}

// readCgroupCPU is the container's CPU time and the CPUs it may use, 0 where
// it may use every CPU of the host.
func readCgroupCPU(hostCPUs int) (usec uint64, limit float64) {
	stat := readTrimmed(filepath.Join(cgroupDir, "cpu.stat"))
	if stat == "" {
		return 0, 0
	}
	for _, l := range strings.Split(stat, "\n") {
		if v, ok := strings.CutPrefix(l, "usage_usec "); ok {
			usec, _ = strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		}
	}
	limit = float64(hostCPUs)
	if f := strings.Fields(readTrimmed(filepath.Join(cgroupDir, "cpu.max"))); len(f) == 2 && f[0] != "max" {
		quota, qErr := strconv.ParseFloat(f[0], 64)
		period, pErr := strconv.ParseFloat(f[1], 64)
		if qErr == nil && pErr == nil && period > 0 {
			limit = min(limit, quota/period)
		}
	}
	if n := countCPUs(readTrimmed(filepath.Join(cgroupDir, "cpuset.cpus.effective"))); n > 0 {
		limit = min(limit, float64(n))
	}
	if hostCPUs == 0 || limit >= float64(hostCPUs) {
		return usec, 0
	}
	return usec, limit
}

// countCPUs counts a cpuset list such as "0-3,6".
func countCPUs(list string) int {
	if list == "" {
		return 0
	}
	n := 0
	for _, part := range strings.Split(list, ",") {
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			return 0
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil {
				return 0
			}
		}
		n += b - a + 1
	}
	return n
}

func interfaceDiagnostics() []diagInterface {
	out := []diagInterface{}
	list, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifi := range list {
		row := diagInterface{Name: ifi.Name, Up: ifi.Flags&net.FlagUp != 0, MTU: ifi.MTU, Addresses: []string{}}
		if addrs, err := ifi.Addrs(); err == nil {
			for _, a := range addrs {
				row.Addresses = append(row.Addresses, shownAddress(a.String()))
			}
		}
		out = append(out, row)
	}
	return out
}

// shownAddress keeps an address of the local network as it is and hides a
// public one behind its family and prefix length: on a host with a public
// address it would say whose machine the bundle comes from.
func shownAddress(cidr string) string {
	p, err := netip.ParsePrefix(cidr)
	if err != nil {
		return "unreadable"
	}
	a := p.Addr()
	if a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified() {
		return cidr
	}
	family := "public IPv6"
	if a.Is4() || a.Is4In6() {
		family = "public IPv4"
	}
	return family + "/" + strconv.Itoa(p.Bits())
}

func mountDiagnostics(mask pathMask) []diagMount {
	out := []diagMount{}
	for p, fsType := range mountTable() {
		// Docker binds its own files below /etc, and /dev holds devices.
		if slices.Contains(pseudoFS, fsType) || strings.HasPrefix(p, "/etc/") || p == "/dev" || strings.HasPrefix(p, "/dev/") {
			continue
		}
		out = append(out, diagMount{Path: p, FSType: fsType})
	}
	slices.SortFunc(out, func(a, b diagMount) int { return strings.Compare(a.Path, b.Path) })
	out = out[:min(len(out), diagMountCap)]
	for i := range out {
		room, err := usageWithin(out[i].Path, diagMountWait)
		out[i].Path = mask.apply(out[i].Path)
		if err != nil {
			out[i].Error = err.Error()
			continue
		}
		out[i].TotalBytes, out[i].FreeBytes = room.Total, room.Free
	}
	return out
}

// mountTable is every mount point with its filesystem type: the kernel's
// table on Linux, the drive letters on Windows and the root elsewhere.
func mountTable() map[string]string {
	out := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(procDir, "self", "mounts")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) >= 3 {
				out[path.Clean(unescapeOctal(f[1]))] = f[2]
			}
		}
		return out
	}
	for _, root := range volumeRoots(string(filepath.Separator)) {
		out[root] = ""
	}
	return out
}

// unescapeOctal decodes the \NNN escapes the kernel writes into mount paths
// for space, tab, newline and backslash.
func unescapeOctal(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// usageWithin measures the filesystem at p, giving up after wait. A probe
// that is still stuck then is left behind.
func usageWithin(p string, wait time.Duration) (diskspace.Space, error) {
	type answer struct {
		room diskspace.Space
		ok   bool
	}
	done := make(chan answer, 1)
	go func() {
		room, ok := diskspace.Usage(p)
		done <- answer{room, ok}
	}()
	select {
	case a := <-done:
		if !a.ok {
			return diskspace.Space{}, errNoRoom
		}
		return a.room, nil
	case <-time.After(wait):
		return diskspace.Space{}, errMountSilent
	}
}

var (
	errMountSilent = errors.New("the filesystem did not answer in time")
	errNoRoom      = errors.New("the filesystem did not say how much room it has")
)

// pathMask hides the parts of a path that name the person: the data folder
// and the home folder, which on a desktop sit under the user's own name.
type pathMask struct {
	data, home string
}

func newPathMask(dataDir string) pathMask {
	home, _ := os.UserHomeDir()
	return pathMask{data: dataDir, home: home}
}

// apply masks every occurrence in s, which may be a path or a sentence that
// quotes one.
func (m pathMask) apply(s string) string {
	s = replacePathPrefix(s, m.data, "<data>")
	s = replacePathPrefix(s, m.home, "~")
	if user := filepath.Base(m.home); len(m.home) > 1 && user != "." && user != string(filepath.Separator) {
		s = strings.ReplaceAll(s, "/media/"+user+"/", "/media/<user>/")
		if strings.HasSuffix(s, "/media/"+user) {
			s = strings.TrimSuffix(s, user) + "<user>"
		}
	}
	return s
}

// replacePathPrefix replaces dir wherever it stands as a whole folder in s,
// so masking /data leaves /database alone.
func replacePathPrefix(s, dir, with string) string {
	dir = strings.TrimRight(dir, `/\`)
	if len(dir) < 2 {
		return s
	}
	flags := ""
	if runtime.GOOS == "windows" {
		flags = "(?i)"
	}
	re := regexp.MustCompile(flags + regexp.QuoteMeta(dir) + `($|[/\\"'\s:;,)])`)
	return re.ReplaceAllString(s, with+"$1")
}
