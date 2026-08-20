package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type Process struct {
	PID       int
	PPID      int
	App       string
	AppKey    string
	appBound  bool
	User      string
	Priority  int
	Nice      int
	Virtual   uint64
	Resident  uint64
	CPU       float64
	Memory    float64
	CPUTime   uint64
	StartTime uint64
	State     string
	Threads   int
	Command   string
}

const (
	maxProcCommandBytes  = 64 << 10
	maxProcMetadataBytes = 64 << 10
)

type CPUCoreUsage struct {
	ID      int
	Percent float64
}

type Snapshot struct {
	CPUPercent         float64
	CoreCPU            []CPUCoreUsage
	MemoryTotal        uint64
	MemoryUsed         uint64
	SwapTotal          uint64
	SwapUsed           uint64
	Load               [3]float64
	Uptime             time.Duration
	Cores              int
	Processes          []Process
	Running            int
	Threads            int
	DiskReadRate       float64
	DiskWriteRate      float64
	NetworkReceiveRate float64
	NetworkSendRate    float64
	CapturedAt         time.Time
}

type Sampler struct {
	procRoot        string
	previousTotal   uint64
	previousIdle    uint64
	previousCoreCPU map[int]cpuCounters
	processTicks    map[int]uint64
	usernames       map[string]string
	previousAt      time.Time
	diskRead        uint64
	diskWrite       uint64
	networkRx       uint64
	networkTx       uint64
	diskReady       bool
	networkReady    bool
}

func NewSampler(root string) *Sampler {
	return &Sampler{
		procRoot:        root,
		previousCoreCPU: make(map[int]cpuCounters),
		processTicks:    make(map[int]uint64),
		usernames:       make(map[string]string),
	}
}

func (s *Sampler) Sample() (Snapshot, error) {
	var snap Snapshot
	snap.CapturedAt = time.Now()

	aggregate, cores, err := readCPUStats(filepath.Join(s.procRoot, "stat"))
	if err != nil {
		return snap, err
	}
	total, idle := aggregate.total, aggregate.idle
	var deltaTotal uint64
	if total >= s.previousTotal && idle >= s.previousIdle {
		deltaTotal = total - s.previousTotal
	}
	if s.previousTotal != 0 {
		snap.CPUPercent = cpuUsageSince(cpuCounters{total: s.previousTotal, idle: s.previousIdle}, aggregate)
	}
	s.previousTotal, s.previousIdle = total, idle
	snap.Cores = len(cores)
	if snap.Cores == 0 {
		snap.Cores = runtime.NumCPU()
	}
	nextCoreCPU := make(map[int]cpuCounters, len(cores))
	for _, current := range cores {
		usage := CPUCoreUsage{ID: current.id}
		if previous, ok := s.previousCoreCPU[current.id]; ok {
			usage.Percent = cpuUsageSince(previous, current)
		}
		snap.CoreCPU = append(snap.CoreCPU, usage)
		nextCoreCPU[current.id] = current
	}
	s.previousCoreCPU = nextCoreCPU

	mem, err := readMemory(filepath.Join(s.procRoot, "meminfo"))
	if err != nil {
		return snap, err
	}
	snap.MemoryTotal = mem["MemTotal"] * 1024
	available := mem["MemAvailable"] * 1024
	if snap.MemoryTotal >= available {
		snap.MemoryUsed = snap.MemoryTotal - available
	}
	snap.SwapTotal = mem["SwapTotal"] * 1024
	swapFree := mem["SwapFree"] * 1024
	if snap.SwapTotal >= swapFree {
		snap.SwapUsed = snap.SwapTotal - swapFree
	}
	snap.Load, _ = readLoad(filepath.Join(s.procRoot, "loadavg"))
	snap.Uptime, _ = readUptime(filepath.Join(s.procRoot, "uptime"))
	s.sampleIORates(&snap)

	entries, err := os.ReadDir(s.procRoot)
	if err != nil {
		return snap, err
	}
	currentTicks := make(map[int]uint64)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		process, ticks, err := s.readProcess(pid, snap.MemoryTotal)
		if err != nil {
			continue // Processes can disappear or become inaccessible mid-sample.
		}
		currentTicks[pid] = ticks
		if previous, ok := s.processTicks[pid]; ok && deltaTotal > 0 && ticks >= previous {
			process.CPU = float64(ticks-previous) / float64(deltaTotal) * float64(snap.Cores) * 100
		}
		if process.State == "R" {
			snap.Running++
		}
		snap.Threads += process.Threads
		snap.Processes = append(snap.Processes, process)
	}
	s.processTicks = currentTicks
	resolveProcessGroups(snap.Processes)
	return snap, nil
}

func (s *Sampler) sampleIORates(snap *Snapshot) {
	diskRead, diskWrite, diskErr := readDiskCounters(filepath.Join(s.procRoot, "diskstats"), "/sys/class/block")
	networkRx, networkTx, networkErr := readNetworkCounters(filepath.Join(s.procRoot, "net/dev"), "/sys/class/net")
	elapsed := snap.CapturedAt.Sub(s.previousAt).Seconds()
	if !s.previousAt.IsZero() && elapsed > 0 {
		if diskErr == nil && s.diskReady && diskRead >= s.diskRead && diskWrite >= s.diskWrite {
			snap.DiskReadRate = float64(diskRead-s.diskRead) / elapsed
			snap.DiskWriteRate = float64(diskWrite-s.diskWrite) / elapsed
		}
		if networkErr == nil && s.networkReady && networkRx >= s.networkRx && networkTx >= s.networkTx {
			snap.NetworkReceiveRate = float64(networkRx-s.networkRx) / elapsed
			snap.NetworkSendRate = float64(networkTx-s.networkTx) / elapsed
		}
	}
	if diskErr == nil {
		s.diskRead, s.diskWrite = diskRead, diskWrite
		s.diskReady = true
	}
	if networkErr == nil {
		s.networkRx, s.networkTx = networkRx, networkTx
		s.networkReady = true
	}
	s.previousAt = snap.CapturedAt
}

func readDiskCounters(procPath, sysPath string) (readBytes, writeBytes uint64, err error) {
	devices := make(map[string]bool)
	entries, err := os.ReadDir(sysPath)
	if err != nil {
		return 0, 0, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "zram") || strings.HasPrefix(name, "dm-") || strings.HasPrefix(name, "md") {
			continue
		}
		if _, err := os.Stat(filepath.Join(sysPath, name, "partition")); err == nil {
			continue
		}
		devices[name] = true
	}
	file, err := os.Open(procPath)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 14 || !devices[fields[2]] {
			continue
		}
		sectorsRead, readErr := strconv.ParseUint(fields[5], 10, 64)
		sectorsWritten, writeErr := strconv.ParseUint(fields[9], 10, 64)
		if readErr == nil && writeErr == nil {
			readBytes += sectorsRead * 512
			writeBytes += sectorsWritten * 512
		}
	}
	return readBytes, writeBytes, scanner.Err()
}

func readNetworkCounters(procPath, sysPath string) (received, sent uint64, err error) {
	physical := make(map[string]bool)
	entries, err := os.ReadDir(sysPath)
	if err != nil {
		return 0, 0, err
	}
	for _, entry := range entries {
		if entry.Name() == "lo" {
			continue
		}
		if _, err := os.Stat(filepath.Join(sysPath, entry.Name(), "device")); err == nil {
			physical[entry.Name()] = true
		}
	}
	usePhysical := len(physical) > 0
	file, err := os.Open(procPath)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, values, ok := strings.Cut(scanner.Text(), ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "lo" || (usePhysical && !physical[name]) {
			continue
		}
		fields := strings.Fields(values)
		if len(fields) < 16 {
			continue
		}
		rx, rxErr := strconv.ParseUint(fields[0], 10, 64)
		tx, txErr := strconv.ParseUint(fields[8], 10, 64)
		if rxErr == nil && txErr == nil {
			received += rx
			sent += tx
		}
	}
	return received, sent, scanner.Err()
}

type cpuCounters struct {
	idle  uint64
	id    int
	total uint64
}

func readCPUStats(path string) (cpuCounters, []cpuCounters, error) {
	file, err := os.Open(path)
	if err != nil {
		return cpuCounters{}, nil, err
	}
	defer file.Close()

	aggregate := cpuCounters{id: -1}
	var cores []cpuCounters
	foundAggregate := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 || (fields[0] != "cpu" && !strings.HasPrefix(fields[0], "cpu")) {
			if foundAggregate {
				break
			}
			continue
		}
		if len(fields) < 5 {
			return cpuCounters{}, nil, errors.New("invalid /proc/stat CPU line")
		}
		counters, parseErr := parseCPUCounters(fields)
		if parseErr != nil {
			return cpuCounters{}, nil, parseErr
		}
		if fields[0] == "cpu" {
			counters.id = -1
			aggregate = counters
			foundAggregate = true
			continue
		}
		id, parseErr := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
		if parseErr != nil {
			return cpuCounters{}, nil, errors.New("invalid /proc/stat CPU identifier")
		}
		counters.id = id
		cores = append(cores, counters)
	}
	if err := scanner.Err(); err != nil {
		return cpuCounters{}, nil, err
	}
	if !foundAggregate {
		return cpuCounters{}, nil, errors.New("missing /proc/stat aggregate CPU line")
	}
	return aggregate, cores, nil
}

func parseCPUCounters(fields []string) (cpuCounters, error) {
	var counters cpuCounters
	values := make([]uint64, 0, len(fields)-1)
	for index, field := range fields[1:] {
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return cpuCounters{}, err
		}
		values = append(values, value)
		// guest and guest_nice are already included in user and nice.
		if index < 8 {
			counters.total += value
		}
	}
	counters.idle = values[3]
	if len(values) > 4 {
		counters.idle += values[4]
	}
	return counters, nil
}

func readCPU(path string) (total, idle uint64, err error) {
	aggregate, _, err := readCPUStats(path)
	return aggregate.total, aggregate.idle, err
}

func cpuUsageSince(previous, current cpuCounters) float64 {
	if current.total <= previous.total || current.idle < previous.idle {
		return 0
	}
	deltaTotal := current.total - previous.total
	deltaIdle := current.idle - previous.idle
	if deltaIdle >= deltaTotal {
		return 0
	}
	return 100 * float64(deltaTotal-deltaIdle) / float64(deltaTotal)
}

func readMemory(path string) (map[string]uint64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := make(map[string]uint64)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err == nil {
			values[strings.TrimSuffix(fields[0], ":")] = value
		}
	}
	return values, scanner.Err()
}

func readLoad(path string) ([3]float64, error) {
	var result [3]float64
	data, err := os.ReadFile(path)
	if err != nil {
		return result, err
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return result, errors.New("invalid /proc/loadavg")
	}
	for i := range 3 {
		result[i], err = strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

func readUptime(path string) (time.Duration, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0, errors.New("invalid /proc/uptime")
	}
	seconds, err := strconv.ParseFloat(fields[0], 64)
	return time.Duration(seconds * float64(time.Second)), err
}

func (s *Sampler) readProcess(pid int, memoryTotal uint64) (Process, uint64, error) {
	dir := filepath.Join(s.procRoot, strconv.Itoa(pid))
	data, err := readLimitedFile(filepath.Join(dir, "stat"), maxProcMetadataBytes)
	if err != nil {
		return Process{}, 0, err
	}
	line := string(data)
	open, close := strings.IndexByte(line, '('), strings.LastIndexByte(line, ')')
	if open < 0 || close <= open || close+2 >= len(line) {
		return Process{}, 0, errors.New("invalid process stat")
	}
	comm := line[open+1 : close]
	fields := strings.Fields(line[close+2:])
	if len(fields) < 22 {
		return Process{}, 0, errors.New("short process stat")
	}
	parseInt := func(index int) int64 {
		value, _ := strconv.ParseInt(fields[index], 10, 64)
		return value
	}
	parseUint := func(index int) uint64 {
		value, _ := strconv.ParseUint(fields[index], 10, 64)
		return value
	}
	utime, stime := parseUint(11), parseUint(12)
	residentPages := parseUint(21)
	pageSize := uint64(os.Getpagesize()) // #nosec G115 -- Go guarantees a positive page-size int.
	residentBytes := ^uint64(0)
	if pageSize == 0 || residentPages <= (^uint64(0))/pageSize {
		residentBytes = residentPages * pageSize
	}
	process := Process{
		PID: pid, PPID: int(parseInt(1)), State: fields[0], Priority: int(parseInt(15)), Nice: int(parseInt(16)),
		Threads: int(parseInt(17)), Virtual: parseUint(20), Resident: residentBytes,
		CPUTime: utime + stime, StartTime: parseUint(19), Command: comm,
	}
	process.App = applicationName(comm)
	process.AppKey = "exe:" + strings.ToLower(comm)
	if memoryTotal > 0 {
		process.Memory = float64(process.Resident) / float64(memoryTotal) * 100
	}
	if command, err := readLimitedFile(filepath.Join(dir, "cmdline"), maxProcCommandBytes); err == nil && len(command) > 0 {
		process.Command = strings.TrimSpace(strings.ReplaceAll(string(command), "\x00", " "))
	}
	if executable, err := os.Readlink(filepath.Join(dir, "exe")); err == nil && executable != "" {
		executable = strings.TrimSuffix(executable, " (deleted)")
		process.App = applicationName(filepath.Base(executable))
		process.AppKey = "exe:" + strings.ToLower(executable)
	}
	if id := readCgroupAppID(filepath.Join(dir, "cgroup")); id != "" {
		process.App, process.AppKey, process.appBound = applicationIDName(id), "app:"+strings.ToLower(id), true
	} else if id := readFlatpakID(filepath.Join(dir, "root", ".flatpak-info")); id != "" {
		process.App, process.AppKey, process.appBound = applicationIDName(id), "app:"+strings.ToLower(id), true
	}
	process.User = s.readUsername(filepath.Join(dir, "status"))
	return process, utime + stime, nil
}

func readLimitedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit))
}

func readProcessStartTime(path string) (uint64, error) {
	data, err := readLimitedFile(path, maxProcMetadataBytes)
	if err != nil {
		return 0, err
	}
	line := string(data)
	close := strings.LastIndexByte(line, ')')
	if close < 0 || close+2 >= len(line) {
		return 0, errors.New("invalid process stat")
	}
	fields := strings.Fields(line[close+2:])
	if len(fields) <= 19 {
		return 0, errors.New("short process stat")
	}
	return strconv.ParseUint(fields[19], 10, 64)
}

// terminate uses a pidfd and revalidates process start time, preventing an
// unrelated process from being signaled if Linux reused the sampled PID.
func (s *Sampler) terminate(process Process) error {
	pidfd, err := unix.PidfdOpen(process.PID, 0)
	if err != nil {
		return fmt.Errorf("open pidfd: %w", err)
	}
	defer unix.Close(pidfd)

	startTime, err := readProcessStartTime(filepath.Join(s.procRoot, strconv.Itoa(process.PID), "stat"))
	if err != nil {
		return fmt.Errorf("revalidate process: %w", err)
	}
	if process.StartTime == 0 || startTime != process.StartTime {
		return errors.New("process identity changed")
	}
	if err := unix.PidfdSendSignal(pidfd, unix.SIGTERM, nil, 0); err != nil {
		return fmt.Errorf("send SIGTERM: %w", err)
	}
	return nil
}

func resolveProcessGroups(processes []Process) {
	byPID := make(map[int]*Process, len(processes))
	for i := range processes {
		byPID[processes[i].PID] = &processes[i]
	}
	for i := range processes {
		process := &processes[i]
		if process.appBound {
			continue
		}
		parentPID := process.PPID
		for depth := 0; depth < 24 && parentPID > 0; depth++ {
			parent := byPID[parentPID]
			if parent == nil || parent.User != process.User {
				break
			}
			if parent.appBound {
				process.App, process.AppKey, process.appBound = parent.App, parent.AppKey, true
				break
			}
			parentPID = parent.PPID
		}
	}
}

func readFlatpakID(path string) string {
	data, err := readLimitedFile(path, maxProcMetadataBytes)
	if err != nil {
		return ""
	}
	inApplicationSection := false
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inApplicationSection = line == "[Application]"
			continue
		}
		if inApplicationSection {
			if id, ok := strings.CutPrefix(line, "name="); ok {
				return strings.TrimSpace(id)
			}
		}
	}
	return ""
}

func readCgroupAppID(path string) string {
	data, err := readLimitedFile(path, maxProcMetadataBytes)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		for _, component := range strings.Split(parts[2], "/") {
			if id := parseAppUnit(component); id != "" {
				return id
			}
		}
	}
	return ""
}

func parseAppUnit(unit string) string {
	if strings.HasPrefix(unit, "snap.") && strings.HasSuffix(unit, ".scope") {
		name := strings.TrimSuffix(strings.TrimPrefix(unit, "snap."), ".scope")
		parts := strings.Split(name, ".")
		if len(parts) >= 2 {
			return parts[0] + "_" + strings.Split(parts[1], "-")[0]
		}
	}
	prefix := ""
	for _, candidate := range []string{"apps-", "app-", "flatpak-", "dbus-"} {
		if strings.HasPrefix(unit, candidate) {
			prefix = candidate
			break
		}
	}
	if prefix == "" {
		return ""
	}
	value := strings.TrimPrefix(unit, prefix)
	switch {
	case strings.HasSuffix(value, ".scope"):
		value = strings.TrimSuffix(value, ".scope")
		if cut := strings.LastIndexByte(value, '-'); cut > 0 {
			value = value[:cut]
		}
	case strings.HasSuffix(value, ".service"):
		value = strings.TrimSuffix(value, ".service")
		value = strings.Split(value, "@")[0]
	case strings.HasSuffix(value, ".slice"):
		value = strings.TrimSuffix(value, ".slice")
		value = strings.Split(value, "@")[0]
	default:
		return ""
	}
	// XDG launchers commonly prefix the desktop ID (gnome-, KDE-, flatpak-).
	if cut := strings.IndexByte(value, '-'); cut > 0 && strings.Contains(value[cut+1:], ".") {
		value = value[cut+1:]
	}
	value = unescapeSystemd(value)
	if value == "" || !strings.Contains(value, ".") {
		return ""
	}
	return value
}

func unescapeSystemd(value string) string {
	var result strings.Builder
	for i := 0; i < len(value); {
		if i+3 < len(value) && value[i] == '\\' && value[i+1] == 'x' {
			decoded, err := strconv.ParseUint(value[i+2:i+4], 16, 8)
			if err == nil {
				result.WriteByte(byte(decoded))
				i += 4
				continue
			}
		}
		result.WriteByte(value[i])
		i++
	}
	return result.String()
}

func applicationIDName(id string) string {
	normalized := strings.ToLower(id)
	switch normalized {
	case "com.visualstudio.code":
		return "Visual Studio Code"
	case "app.zen_browser.zen", "io.github.zen_browser.zen", "org.mozilla.zen":
		return "Zen Browser"
	case "com.discordapp.discord":
		return "Discord"
	case "org.gnome.shell":
		return "GNOME Shell"
	case "org.gnome.nautilus":
		return "Files"
	case "org.gnome.software":
		return "Software"
	case "org.gnome.console", "org.gnome.terminal":
		return "Terminal"
	case "org.mozilla.firefox":
		return "Firefox"
	}
	parts := strings.Split(id, ".")
	name := parts[len(parts)-1]
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	if name == "" {
		return id
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func applicationName(executable string) string {
	name := strings.TrimSpace(strings.TrimPrefix(filepath.Base(executable), "-"))
	switch strings.ToLower(name) {
	case "code", "code-insiders":
		return "Visual Studio Code"
	case "zen", "zen-browser":
		return "Zen Browser"
	case "gnome-software":
		return "Software"
	case "gnome-terminal-server", "kgx":
		return "Terminal"
	case "missioncenter", "mission-center":
		return "Mission Center"
	case "firefox":
		return "Firefox"
	case "chromium", "chromium-browser":
		return "Chromium"
	case "google-chrome", "google-chrome-stable":
		return "Google Chrome"
	case "discord":
		return "Discord"
	}
	if name == "" {
		return "Unknown"
	}
	return name
}

func (s *Sampler) readUsername(statusPath string) string {
	file, err := os.Open(statusPath)
	if err != nil {
		return "?"
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	uid := ""
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), "Uid:") {
			fields := strings.Fields(scanner.Text())
			if len(fields) > 1 {
				uid = fields[1]
			}
			break
		}
	}
	if uid == "" {
		return "?"
	}
	if name, ok := s.usernames[uid]; ok {
		return name
	}
	name := uid
	if account, err := user.LookupId(uid); err == nil {
		name = account.Username
	}
	s.usernames[uid] = name
	return name
}

type sortMode int

const (
	sortCPU sortMode = iota
	sortMemory
	sortTime
	sortPID
)

func sortProcesses(processes []Process, mode sortMode) {
	sort.SliceStable(processes, func(i, j int) bool {
		switch mode {
		case sortMemory:
			return processes[i].Resident > processes[j].Resident
		case sortTime:
			return processes[i].CPUTime > processes[j].CPUTime
		case sortPID:
			return processes[i].PID < processes[j].PID
		default:
			return processes[i].CPU > processes[j].CPU
		}
	})
}

func formatBytes(value uint64) string {
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%dB", value)
	}
	div, exp := uint64(unit), 0
	for n := value / unit; n >= unit && exp < 5; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(value)/float64(div), "KMGTPE"[exp])
}

func formatCPUTime(ticks uint64) string {
	seconds := ticks / 100 // Linux USER_HZ is 100 on the supported targets.
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, (seconds/60)%60, seconds%60)
}
