package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFixture(t *testing.T, dir, name, contents string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadCPU(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "stat", "cpu  100 20 30 400 10 5 2 1 99 88\ncpu0 50 10 10 200 5\ncpu2 50 10 20 200 5\nintr 123\n")
	total, idle, err := readCPU(filepath.Join(dir, "stat"))
	if err != nil {
		t.Fatal(err)
	}
	if total != 568 || idle != 410 {
		t.Fatalf("total=%d idle=%d", total, idle)
	}
	aggregate, cores, err := readCPUStats(filepath.Join(dir, "stat"))
	if err != nil {
		t.Fatal(err)
	}
	if aggregate.total != total || aggregate.idle != idle {
		t.Fatalf("aggregate=%#v", aggregate)
	}
	if len(cores) != 2 || cores[0].id != 0 || cores[1].id != 2 {
		t.Fatalf("unexpected core counters: %#v", cores)
	}
}

func TestCPUUsageSince(t *testing.T) {
	previous := cpuCounters{total: 100, idle: 50}
	current := cpuCounters{total: 140, idle: 60}
	if got := cpuUsageSince(previous, current); got != 75 {
		t.Fatalf("cpuUsageSince = %.1f, want 75", got)
	}
	if got := cpuUsageSince(current, previous); got != 0 {
		t.Fatalf("counter reset usage = %.1f, want 0", got)
	}
}

func TestCoreUsageText(t *testing.T) {
	cores := []CPUCoreUsage{{ID: 0, Percent: 0}, {ID: 1, Percent: 25}, {ID: 2, Percent: 60}, {ID: 3, Percent: 90}}
	text, rows := coreUsageText(cores, 18, 1)
	if rows != 1 || !strings.Contains(text, "C0") || !strings.Contains(text, "+3 more") || strings.Contains(text, "C1") {
		t.Fatalf("compact core layout = %q (%d rows)", text, rows)
	}
	if coreHeatColor(90) != "crimson" || coreHeatColor(60) != "orange" || coreHeatColor(25) != "yellow" || coreHeatColor(1) != "skyblue" {
		t.Fatal("core heat thresholds are incorrect")
	}
}

func TestSamplerPerCoreCPU(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "stat", "cpu 100 0 0 100\ncpu0 50 0 0 50\ncpu1 50 0 0 50\n")
	writeFixture(t, dir, "meminfo", "MemTotal: 1000 kB\nMemAvailable: 500 kB\n")
	writeFixture(t, dir, "loadavg", "0.1 0.2 0.3 1/1 1\n")
	writeFixture(t, dir, "uptime", "100.0 50.0\n")

	sampler := NewSampler(dir)
	first, err := sampler.Sample()
	if err != nil {
		t.Fatal(err)
	}
	if len(first.CoreCPU) != 2 || first.CoreCPU[0].Percent != 0 || first.CoreCPU[1].Percent != 0 {
		t.Fatalf("first core sample = %#v", first.CoreCPU)
	}

	writeFixture(t, dir, "stat", "cpu 170 0 0 130\ncpu0 90 0 0 60\ncpu1 80 0 0 70\n")
	second, err := sampler.Sample()
	if err != nil {
		t.Fatal(err)
	}
	if second.CPUPercent != 70 || len(second.CoreCPU) != 2 || second.CoreCPU[0].Percent != 80 || second.CoreCPU[1].Percent != 60 {
		t.Fatalf("second CPU sample = aggregate %.1f, cores %#v", second.CPUPercent, second.CoreCPU)
	}
}

func TestReadMemory(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "meminfo", "MemTotal:       1000 kB\nMemAvailable:    250 kB\n")
	values, err := readMemory(filepath.Join(dir, "meminfo"))
	if err != nil {
		t.Fatal(err)
	}
	if values["MemTotal"] != 1000 || values["MemAvailable"] != 250 {
		t.Fatalf("unexpected values: %#v", values)
	}
}

func TestSortProcesses(t *testing.T) {
	processes := []Process{{PID: 10, CPU: 5, Resident: 50}, {PID: 2, CPU: 20, Resident: 10}}
	sortProcesses(processes, sortCPU)
	if processes[0].PID != 2 {
		t.Fatal("CPU sort failed")
	}
	sortProcesses(processes, sortMemory)
	if processes[0].PID != 10 {
		t.Fatal("memory sort failed")
	}
}

func TestFormatting(t *testing.T) {
	if got := formatBytes(1024 * 1024); got != "1.0MiB" {
		t.Fatalf("formatBytes = %q", got)
	}
	if got := formatUptime(49*time.Hour + 3*time.Minute); got != "2d 01:03" {
		t.Fatalf("formatUptime = %q", got)
	}
}

func TestApplicationName(t *testing.T) {
	if got := applicationName("/usr/bin/code"); got != "Visual Studio Code" {
		t.Fatalf("applicationName = %q", got)
	}
	if got := applicationName("/usr/bin/example-daemon"); got != "example-daemon" {
		t.Fatalf("applicationName fallback = %q", got)
	}
}

func TestGroupedEntries(t *testing.T) {
	app := newMonitorApp()
	app.grouped = true
	app.snapshot.Processes = []Process{
		{PID: 10, App: "Browser", Command: "browser --type=gpu", CPU: 3, Resident: 100},
		{PID: 11, App: "Browser", Command: "browser --type=renderer", CPU: 7, Resident: 200},
		{PID: 20, App: "Editor", Command: "editor", CPU: 2, Resident: 50},
	}
	entries := app.entries()
	if len(entries) != 2 {
		t.Fatalf("collapsed entries = %d, want 2", len(entries))
	}
	if entries[0].Group.Name != "Browser" || entries[0].Process.CPU != 10 || entries[0].Process.Resident != 300 {
		t.Fatalf("unexpected Browser aggregate: %#v", entries[0])
	}
	if entries[1].Group != nil || entries[1].Process.PID != 20 {
		t.Fatalf("singleton process should not become an app: %#v", entries[1])
	}
	app.expanded["name:browser"] = true
	if got := len(app.entries()); got != 4 {
		t.Fatalf("expanded entries = %d, want 4", got)
	}
}

func TestParseAppUnit(t *testing.T) {
	tests := map[string]string{
		"app-gnome-org.gnome.Evince@12345.service":       "org.gnome.Evince",
		"app-flatpak-org.telegram.desktop@12345.service": "org.telegram.desktop",
		"app-org.kde.okular-12345.scope":                 "org.kde.okular",
		"app-org.foo\\x2dbar.App-abcdef.scope":           "org.foo-bar.App",
		"system.slice":                                   "",
	}
	for unit, want := range tests {
		if got := parseAppUnit(unit); got != want {
			t.Errorf("parseAppUnit(%q) = %q, want %q", unit, got, want)
		}
	}
}

func TestResolveProcessGroupsFromParent(t *testing.T) {
	processes := []Process{
		{PID: 100, PPID: 1, User: "alice", App: "Zen Browser", AppKey: "app:zen", appBound: true},
		{PID: 101, PPID: 100, User: "alice", App: "libopenh264", AppKey: "exe:libopenh264"},
		{PID: 102, PPID: 101, User: "alice", App: "contentproc", AppKey: "exe:contentproc"},
	}
	resolveProcessGroups(processes)
	for _, process := range processes {
		if process.AppKey != "app:zen" || process.App != "Zen Browser" {
			t.Fatalf("PID %d did not inherit app identity: %#v", process.PID, process)
		}
	}
}

func TestUsageHeatColors(t *testing.T) {
	if cpuHeatColor(36) != "crimson" || cpuHeatColor(20) != "orange" || cpuHeatColor(8) != "yellow" {
		t.Fatal("CPU heat thresholds are incorrect")
	}
	if memoryHeatColor(12) != "crimson" || memoryHeatColor(3) != "yellow" || memoryHeatColor(1) != "green" {
		t.Fatal("memory heat thresholds are incorrect")
	}
	if got := memoryUsageCell(4, 1<<30); got != "[ 4.0%](fg:yellow,mod:bold)[  1.00G](fg:yellow)" {
		t.Fatalf("memory usage cell = %q", got)
	}
}

func TestReadDiskCounters(t *testing.T) {
	dir := t.TempDir()
	sys := filepath.Join(dir, "block")
	if err := os.MkdirAll(filepath.Join(sys, "sda"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sys, "sda1"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(sys, "sda1"), "partition", "1\n")
	writeFixture(t, dir, "diskstats", "8 0 sda 1 0 100 0 1 0 50 0 0 0 0\n8 1 sda1 1 0 999 0 1 0 999 0 0 0 0\n")
	read, written, err := readDiskCounters(filepath.Join(dir, "diskstats"), sys)
	if err != nil {
		t.Fatal(err)
	}
	if read != 100*512 || written != 50*512 {
		t.Fatalf("disk counters = %d/%d", read, written)
	}
}

func TestReadNetworkCounters(t *testing.T) {
	dir := t.TempDir()
	sys := filepath.Join(dir, "net")
	if err := os.MkdirAll(filepath.Join(sys, "eth0", "device"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sys, "veth0"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, dir, "dev", "Inter-| Receive | Transmit\neth0: 1000 0 0 0 0 0 0 0 250 0 0 0 0 0 0 0\nveth0: 9000 0 0 0 0 0 0 0 8000 0 0 0 0 0 0 0\n")
	rx, tx, err := readNetworkCounters(filepath.Join(dir, "dev"), sys)
	if err != nil {
		t.Fatal(err)
	}
	if rx != 1000 || tx != 250 {
		t.Fatalf("network counters = %d/%d", rx, tx)
	}
}

func TestRateFormattingAndHistory(t *testing.T) {
	if got := formatRate(4.2 * 1024 * 1024); got != "4.2M/s" {
		t.Fatalf("formatRate = %q", got)
	}
	if got := formatRate(380 * 1024); got != "380K/s" {
		t.Fatalf("formatRate = %q", got)
	}
	history := make([]float64, 120)
	history = appendHistory(history, 42)
	if len(history) != 120 || history[len(history)-1] != 42 {
		t.Fatal("history limit is broken")
	}
}

func TestFreezeKeepsProcessOrderWhileMetricsChange(t *testing.T) {
	app := newMonitorApp()
	app.snapshot.Processes = []Process{{PID: 1, CPU: 20}, {PID: 2, CPU: 10}}
	app.toggleFreeze()

	app.snapshot.Processes = []Process{{PID: 1, CPU: 1}, {PID: 2, CPU: 30}, {PID: 3, CPU: 40}}
	entries := app.entries()
	if entries[0].Process.PID != 1 || entries[1].Process.PID != 2 || entries[2].Process.PID != 3 {
		t.Fatalf("frozen PIDs = %d, %d, %d; want 1, 2, 3", entries[0].Process.PID, entries[1].Process.PID, entries[2].Process.PID)
	}

	app.toggleFreeze()
	entries = app.entries()
	if entries[0].Process.PID != 3 || entries[1].Process.PID != 2 || entries[2].Process.PID != 1 {
		t.Fatalf("resumed PIDs = %d, %d, %d; want 3, 2, 1", entries[0].Process.PID, entries[1].Process.PID, entries[2].Process.PID)
	}
}

func TestZoomDensityIsClamped(t *testing.T) {
	app := newMonitorApp()
	app.adjustZoom(5)
	if app.zoom != 1 || app.zoomLabel() != "comfortable" {
		t.Fatalf("zoom in = %d (%s)", app.zoom, app.zoomLabel())
	}
	app.adjustZoom(-5)
	if app.zoom != -1 || app.zoomLabel() != "compact" {
		t.Fatalf("zoom out = %d (%s)", app.zoom, app.zoomLabel())
	}
}

func TestSanitizeDisplayText(t *testing.T) {
	input := "[fake](fg:red)\x1b]8;;https://example.com\aClick\x1b]8;;\a\u202eexe"
	got := sanitizeDisplayText(input)
	if got != "［fake］(fg:red)］8;;https://example.comClick］8;;exe" {
		t.Fatalf("sanitizeDisplayText = %q", got)
	}
	if strings.ContainsAny(got, "[]\x1b\a") {
		t.Fatalf("unsafe display characters remain in %q", got)
	}
}

func TestReadProcessStartTime(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "stat", "123 (worker) S 1 0 0 0 0 0 0 0 0 0 10 5 0 0 20 0 1 0 4242 1000 2\n")
	got, err := readProcessStartTime(filepath.Join(dir, "stat"))
	if err != nil {
		t.Fatal(err)
	}
	if got != 4242 {
		t.Fatalf("start time = %d, want 4242", got)
	}
}

func TestReadFlatpakIDFromMetadata(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, ".flatpak-info", "[Application]\nname=org.example.App\nruntime=example\n")
	if got := readFlatpakID(filepath.Join(dir, ".flatpak-info")); got != "org.example.App" {
		t.Fatalf("Flatpak ID = %q", got)
	}
}

func TestReadLimitedFileCapsProcessText(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "cmdline", strings.Repeat("x", 128))
	got, err := readLimitedFile(filepath.Join(dir, "cmdline"), 16)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 16 {
		t.Fatalf("bounded read returned %d bytes, want 16", len(got))
	}
}

func TestTerminationIsOptIn(t *testing.T) {
	app := newMonitorApp()
	app.snapshot.Processes = []Process{{PID: 100, StartTime: 1}}
	app.beginTerminate()
	if app.confirming {
		t.Fatal("termination confirmation opened in read-only mode")
	}
	if !strings.Contains(app.status, "--allow-terminate") {
		t.Fatalf("unexpected read-only status: %q", app.status)
	}
}
