package main

import (
	"fmt"
	"image"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	ui "github.com/metaspartan/gotui/v5"
	"github.com/metaspartan/gotui/v5/widgets"
)

var (
	colorBackground = ui.NewColorRGB(7, 11, 20)
	colorPanel      = ui.NewColorRGB(14, 21, 34)
	colorPanelSoft  = ui.NewColorRGB(24, 35, 55)
	colorSelection  = ui.NewColorRGB(37, 99, 235)
	colorBorder     = ui.NewColorRGB(44, 59, 82)
	colorText       = ui.NewColorRGB(226, 232, 240)
	colorMuted      = ui.NewColorRGB(125, 139, 161)
	colorCyan       = ui.NewColorRGB(34, 211, 238)
	colorBlue       = ui.NewColorRGB(96, 165, 250)
	colorGreen      = ui.NewColorRGB(52, 211, 153)
	colorAmber      = ui.NewColorRGB(251, 191, 36)
	colorRed        = ui.NewColorRGB(251, 113, 133)
	colorPurple     = ui.NewColorRGB(192, 132, 252)
)

type monitorApp struct {
	sampler          *Sampler
	snapshot         Snapshot
	sortBy           sortMode
	selected         int
	grouped          bool
	expanded         map[string]bool
	frozen           bool
	frozenOrder      map[string]int
	zoom             int
	query            string
	searching        bool
	confirming       bool
	helping          bool
	allowTerminate   bool
	input            *widgets.Input
	table            *widgets.Table
	tableTop         int
	tableRowOffset   int
	tableRowStride   int
	status           string
	diskReadHistory  []float64
	diskWriteHistory []float64
	networkRxHistory []float64
	networkTxHistory []float64
}

type appGroup struct {
	Key       string
	Name      string
	Processes []Process
	Summary   Process
}

type displayEntry struct {
	Group   *appGroup
	Process Process
	Child   bool
}

func newMonitorApp() *monitorApp {
	return &monitorApp{sampler: NewSampler("/proc"), sortBy: sortCPU, input: widgets.NewInput(), expanded: make(map[string]bool)}
}

func (a *monitorApp) refresh() {
	snapshot, err := a.sampler.Sample()
	if err != nil {
		a.status = "Read error: " + err.Error()
		return
	}
	a.snapshot = snapshot
	a.diskReadHistory = appendHistory(a.diskReadHistory, snapshot.DiskReadRate)
	a.diskWriteHistory = appendHistory(a.diskWriteHistory, snapshot.DiskWriteRate)
	a.networkRxHistory = appendHistory(a.networkRxHistory, snapshot.NetworkReceiveRate)
	a.networkTxHistory = appendHistory(a.networkTxHistory, snapshot.NetworkSendRate)
	if a.selected >= len(a.entries()) {
		a.selected = max(0, len(a.entries())-1)
	}
}

func (a *monitorApp) processes() []Process {
	result := make([]Process, 0, len(a.snapshot.Processes))
	query := strings.ToLower(strings.TrimSpace(a.query))
	for _, process := range a.snapshot.Processes {
		if query == "" || strings.Contains(strings.ToLower(process.Command), query) || strings.Contains(strings.ToLower(process.User), query) || strconvItoa(process.PID) == query {
			result = append(result, process)
		}
	}
	sortProcesses(result, a.sortBy)
	return result
}

func strconvItoa(value int) string { return fmt.Sprintf("%d", value) }

func (a *monitorApp) entries() []displayEntry {
	processes := a.processes()
	if !a.grouped {
		entries := make([]displayEntry, 0, len(processes))
		for _, process := range processes {
			entries = append(entries, displayEntry{Process: process})
		}
		return a.applyFrozenOrder(entries)
	}

	byKey := make(map[string]*appGroup)
	for _, process := range processes {
		key := process.AppKey
		if key == "" {
			key = "name:" + strings.ToLower(process.App)
		}
		group := byKey[key]
		if group == nil {
			group = &appGroup{Key: key, Name: process.App, Summary: process}
			group.Summary.Command = process.App
			group.Summary.Resident = 0
			group.Summary.Virtual = 0
			group.Summary.CPU = 0
			group.Summary.Memory = 0
			group.Summary.CPUTime = 0
			group.Summary.Threads = 0
			byKey[key] = group
		}
		group.Processes = append(group.Processes, process)
		group.Summary.Resident += process.Resident
		group.Summary.Virtual += process.Virtual
		group.Summary.CPU += process.CPU
		group.Summary.Memory += process.Memory
		group.Summary.CPUTime += process.CPUTime
		group.Summary.Threads += process.Threads
		if process.State == "R" {
			group.Summary.State = "R"
		}
		if process.PID < group.Summary.PID {
			group.Summary.PID = process.PID
		}
	}
	groups := make([]*appGroup, 0, len(byKey))
	for _, group := range byKey {
		groups = append(groups, group)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		left, right := groups[i].Summary, groups[j].Summary
		switch a.sortBy {
		case sortMemory:
			return left.Resident > right.Resident
		case sortTime:
			return left.CPUTime > right.CPUTime
		case sortPID:
			return left.PID < right.PID
		default:
			return left.CPU > right.CPU
		}
	})
	entries := make([]displayEntry, 0, len(groups))
	for _, group := range groups {
		// A lone process without an XDG/cgroup app boundary is still a process,
		// not a pretend one-process application.
		if len(group.Processes) == 1 && !group.Processes[0].appBound {
			entries = append(entries, displayEntry{Process: group.Processes[0]})
			continue
		}
		entries = append(entries, displayEntry{Group: group, Process: group.Summary})
		if a.expanded[group.Key] {
			children := append([]Process(nil), group.Processes...)
			sortProcesses(children, a.sortBy)
			for _, process := range children {
				entries = append(entries, displayEntry{Group: group, Process: process, Child: true})
			}
		}
	}
	return a.applyFrozenOrder(entries)
}

func entryIdentity(entry displayEntry) string {
	if entry.Group != nil && !entry.Child {
		return "group:" + entry.Group.Key
	}
	return fmt.Sprintf("pid:%d", entry.Process.PID)
}

func (a *monitorApp) applyFrozenOrder(entries []displayEntry) []displayEntry {
	if !a.frozen {
		return entries
	}
	positions := make(map[string]int, len(entries))
	next := len(a.frozenOrder)
	for _, entry := range entries {
		identity := entryIdentity(entry)
		if position, ok := a.frozenOrder[identity]; ok {
			positions[identity] = position
		} else {
			positions[identity] = next
			a.frozenOrder[identity] = next
			next++
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return positions[entryIdentity(entries[i])] < positions[entryIdentity(entries[j])]
	})
	// Drop exited PIDs so a long-lived frozen view cannot grow without bound.
	a.frozenOrder = make(map[string]int, len(entries))
	for index, entry := range entries {
		a.frozenOrder[entryIdentity(entry)] = index
	}
	return entries
}

func (a *monitorApp) selectedEntry() *displayEntry {
	entries := a.entries()
	if len(entries) == 0 {
		return nil
	}
	a.selected = min(a.selected, len(entries)-1)
	return &entries[a.selected]
}

func (a *monitorApp) selectedProcess() *Process {
	entry := a.selectedEntry()
	if entry == nil {
		return nil
	}
	return &entry.Process
}

func (a *monitorApp) move(delta int) {
	count := len(a.entries())
	if count == 0 {
		a.selected = 0
		return
	}
	a.selected = max(0, min(count-1, a.selected+delta))
}

func (a *monitorApp) toggleGrouping() {
	if a.frozen {
		a.toggleFreeze()
	}
	a.grouped = !a.grouped
	a.selected = 0
}

func (a *monitorApp) toggleFreeze() {
	if a.frozen {
		a.frozen = false
		a.frozenOrder = nil
		a.status = "Process order resumed"
		return
	}
	entries := a.entries()
	a.frozenOrder = make(map[string]int, len(entries))
	for index, entry := range entries {
		a.frozenOrder[entryIdentity(entry)] = index
	}
	a.frozen = true
	a.status = "Process order frozen · metrics still live"
}

func (a *monitorApp) setSort(mode sortMode) {
	wasFrozen := a.frozen
	if wasFrozen {
		a.frozen = false
	}
	a.sortBy = mode
	if wasFrozen {
		a.frozenOrder = nil
		a.toggleFreeze()
	}
}

func (a *monitorApp) adjustZoom(delta int) {
	a.zoom = max(-1, min(1, a.zoom+delta))
	a.status = "Density: " + a.zoomLabel()
}

func (a *monitorApp) zoomLabel() string {
	switch a.zoom {
	case -1:
		return "compact"
	case 1:
		return "comfortable"
	default:
		return "normal"
	}
}

func (a *monitorApp) toggleExpanded() {
	entry := a.selectedEntry()
	if entry == nil || entry.Group == nil || entry.Child {
		return
	}
	a.expanded[entry.Group.Key] = !a.expanded[entry.Group.Key]
}

func (a *monitorApp) beginSearch() {
	a.searching = true
	a.input.Text = a.query
	a.input.Cursor = len([]rune(a.query))
}

func (a *monitorApp) beginTerminate() {
	if !a.allowTerminate {
		a.status = "Read-only mode · restart with --allow-terminate to enable SIGTERM"
		return
	}
	if a.selectedProcess() != nil {
		a.confirming = true
	}
}

func (a *monitorApp) terminateSelected() {
	entry := a.selectedEntry()
	a.confirming = false
	if entry == nil {
		return
	}
	processes := []Process{entry.Process}
	if entry.Group != nil && !entry.Child {
		processes = entry.Group.Processes
	}
	sent, failed := 0, 0
	for _, process := range processes {
		if process.PID == os.Getpid() || process.PID <= 1 {
			failed++
			continue
		}
		if err := a.sampler.terminate(process); err != nil {
			failed++
		} else {
			sent++
		}
	}
	a.status = fmt.Sprintf("SIGTERM sent: %d · failed: %d", sent, failed)
	a.refresh()
}

func block(block *ui.Block, title string) {
	block.Title = " " + title + " "
	block.Border = true
	block.BorderRounded = true
	block.BorderStyle = ui.NewStyle(colorBorder)
	block.TitleStyle = ui.NewStyle(colorCyan, colorPanel, ui.ModifierBold)
	block.BackgroundColor = colorPanel
	block.FillBorder = true
}

func (a *monitorApp) render() {
	w, h := ui.TerminalDimensions()
	ui.ClearBackground(colorBackground)
	if w < 78 || h < 28 {
		message := widgets.NewParagraph()
		block(&message.Block, "TAREQTOP")
		message.Text = fmt.Sprintf("Terminal too small\n\nResize to at least 78 × 28\nCurrent: %d × %d", w, h)
		message.TextStyle = ui.NewStyle(colorText)
		message.TextAlignment = ui.AlignCenter
		message.VerticalAlignment = ui.AlignMiddle
		message.SetRect(0, 0, w, h)
		ui.Render(message)
		return
	}

	items := make([]ui.Drawable, 0, 10)
	header := widgets.NewParagraph()
	header.Border = false
	header.BackgroundColor = colorBackground
	header.TextStyle = ui.NewStyle(colorText)
	header.Text = fmt.Sprintf("  [TAREQTOP](fg:cyan,mod:bold) [linux process monitor](fg:grey)%-*s%s", max(1, w-59), "", a.snapshot.CapturedAt.Format("Mon Jan 02  15:04:05"))
	header.VerticalAlignment = ui.AlignMiddle
	header.SetRect(0, 0, w, 3)
	items = append(items, header)

	maxCoreRows := max(2, min(10, h-24))
	coreText, coreRows := coreUsageText(a.snapshot.CoreCPU, max(1, w/2-2), maxCoreRows)
	metricBottom := 3 + max(4, coreRows+2)
	cpu := widgets.NewParagraph()
	block(&cpu.Block, fmt.Sprintf("CPU · %5.1f%% · %d CORES", a.snapshot.CPUPercent, a.snapshot.Cores))
	cpu.Text = coreText
	cpu.TextStyle = ui.NewStyle(colorText)
	cpu.VerticalAlignment = ui.AlignMiddle
	cpu.SetRect(0, 3, w/2, metricBottom)
	items = append(items, cpu)

	memoryPercent := percent(a.snapshot.MemoryUsed, a.snapshot.MemoryTotal)
	memory := widgets.NewGauge()
	block(&memory.Block, "MEMORY")
	memory.Percent = clampPercent(memoryPercent)
	memory.Label = fmt.Sprintf("%s / %s  %4.1f%%", formatBytes(a.snapshot.MemoryUsed), formatBytes(a.snapshot.MemoryTotal), memoryPercent)
	memory.BarColor = colorGreen
	memory.LabelStyle = ui.NewStyle(colorText)
	memory.BarLabelStyle = ui.NewStyle(colorBackground)
	memory.SetRect(w/2, 3, w, metricBottom)
	items = append(items, memory)

	disk := ratePanel(
		"DISK I/O",
		"↓ READ "+formatRate(a.snapshot.DiskReadRate),
		"↑ WRITE "+formatRate(a.snapshot.DiskWriteRate),
		a.diskReadHistory,
		a.diskWriteHistory,
		colorGreen,
		colorAmber,
	)
	ioBottom := metricBottom + 7
	disk.SetRect(0, metricBottom, w/2, ioBottom)
	items = append(items, disk)

	network := ratePanel(
		"NETWORK",
		"↓ RECEIVE "+formatRate(a.snapshot.NetworkReceiveRate),
		"↑ SEND "+formatRate(a.snapshot.NetworkSendRate),
		a.networkRxHistory,
		a.networkTxHistory,
		colorCyan,
		colorPurple,
	)
	network.SetRect(w/2, metricBottom, w, ioBottom)
	items = append(items, network)

	stats := widgets.NewParagraph()
	block(&stats.Block, "SYSTEM")
	stats.TextStyle = ui.NewStyle(colorText)
	stats.Text = fmt.Sprintf("  Tasks [%-4d](fg:white,mod:bold)  Running [%-3d](fg:green,mod:bold)  Threads [%-5d](fg:white,mod:bold)  Load [%.2f  %.2f  %.2f](fg:yellow,mod:bold)  Uptime [%s](fg:skyblue,mod:bold)  Swap [%s/%s](fg:grey)", len(a.snapshot.Processes), a.snapshot.Running, a.snapshot.Threads, a.snapshot.Load[0], a.snapshot.Load[1], a.snapshot.Load[2], formatUptime(a.snapshot.Uptime), formatBytes(a.snapshot.SwapUsed), formatBytes(a.snapshot.SwapTotal))
	stats.VerticalAlignment = ui.AlignMiddle
	statsBottom := ioBottom + 4
	stats.SetRect(0, ioBottom, w, statsBottom)
	items = append(items, stats)

	a.table = a.processTable(w, h-3-statsBottom)
	a.table.SetRect(0, statsBottom, w, h-3)
	items = append(items, a.table)

	footer := widgets.NewParagraph()
	footer.Border = false
	footer.BackgroundColor = colorBackground
	footer.TextStyle = ui.NewStyle(colorMuted)
	footer.VerticalAlignment = ui.AlignMiddle
	freezeLabel := "Freeze"
	if a.frozen {
		freezeLabel = "Resume"
	}
	if w < 110 {
		footer.Text = " [F1](fg:cyan,mod:bold) Help  [g](fg:cyan,mod:bold) Apps  [f](fg:cyan,mod:bold) " + freezeLabel + "  [+/-](fg:cyan,mod:bold) Zoom  [q](fg:grey,mod:bold) Quit"
	} else {
		footer.Text = " [F1](fg:cyan,mod:bold) Help  [F5](fg:cyan,mod:bold) Refresh  [g](fg:cyan,mod:bold) Apps  [Enter](fg:cyan,mod:bold) Expand  [f](fg:cyan,mod:bold) " + freezeLabel + "  [+/-](fg:cyan,mod:bold) Zoom  [p](fg:cyan,mod:bold) CPU  [m](fg:cyan,mod:bold) Memory  [/](fg:cyan,mod:bold) Filter  [q](fg:grey,mod:bold) Quit"
	}
	if a.allowTerminate {
		footer.Text += "  [F9](fg:crimson,mod:bold) Terminate"
	} else {
		footer.Text += "  [READ ONLY](fg:green,mod:bold)"
	}
	if a.query != "" {
		footer.Text += "  [ FILTER: " + sanitizeDisplayText(a.query) + " ](fg:yellow,mod:bold)"
	} else if a.status != "" {
		footer.Text += "  [" + sanitizeDisplayText(a.status) + "](fg:yellow)"
	}
	footer.SetRect(0, h-3, w, h)
	items = append(items, footer)

	if a.searching {
		items = append(items, a.searchModal(w, h)...)
	}
	if a.confirming {
		items = append(items, a.confirmModal(w, h))
	}
	if a.helping {
		items = append(items, a.helpModal(w, h))
	}
	ui.Render(items...)
}

func (a *monitorApp) processTable(width, height int) *widgets.Table {
	table := widgets.NewTable()
	viewTitle := "PROCESSES"
	if a.grouped {
		viewTitle = "APPS · ENTER TO EXPAND"
	}
	state := a.sortLabel()
	if a.frozen {
		state += " · FROZEN"
	}
	block(&table.Block, viewTitle+" · "+state+" · "+strings.ToUpper(a.zoomLabel()))
	// Separators give every process a compact card-like box while preserving a
	// dense, scan-friendly process table.
	table.RowSeparator = a.zoom >= 0
	table.TextWrap = a.zoom > 0
	table.FillRow = true
	table.ShowCursor = true
	table.CursorColor = colorAmber
	table.TextStyle = ui.NewStyle(colorText, colorPanel)
	table.SelectedRowStyle = ui.NewStyle(ui.ColorWhite, colorSelection, ui.ModifierBold)
	entries := a.entries()
	if len(entries) == 0 {
		a.selected = 0
	} else {
		a.selected = min(a.selected, len(entries)-1)
	}
	innerHeight := max(1, height-2)
	a.tableRowOffset = 1
	a.tableRowStride = 1
	headerRows := 1
	if table.RowSeparator {
		a.tableRowOffset = 2
		a.tableRowStride = 2
		headerRows = 2
	}
	if a.zoom > 0 {
		a.tableRowStride = 3
	}
	visibleCount := max(1, (innerHeight-headerRows)/a.tableRowStride)
	a.tableTop = 0
	if a.selected >= visibleCount {
		a.tableTop = a.selected - visibleCount + 1
	}
	end := min(len(entries), a.tableTop+visibleCount)
	if len(entries) == 0 {
		table.SelectedRow = -1
	} else {
		table.SelectedRow = a.selected - a.tableTop + 1
	}
	table.TitleBottomRight = fmt.Sprintf(" %d rows · %d processes ", len(entries), len(a.processes()))
	table.TitleBottomStyle = ui.NewStyle(colorMuted)

	tier := 0 // Compact terminals keep the measurements but drop less useful columns.
	header := []string{"PID", "USER", "RES", "CPU%", "MEM% / RAM", "TIME", "S", "COMMAND"}
	columnWidths := []int{6, 8, 7, 7, 13, 8, 3, max(7, width-62)}
	if width >= 100 {
		tier = 1
		header = []string{"PID", "USER", "PRI", "NI", "RES", "CPU%", "MEM% / RAM", "TIME", "STATE", "COMMAND"}
		columnWidths = []int{7, 10, 4, 4, 8, 12, 17, 9, 5, max(7, width-88)}
	}
	if width >= 125 {
		tier = 2
		header = []string{"PID", "USER", "PRI", "NI", "VIRT", "RES", "CPU%", "MEM% / RAM", "TIME", "STATE", "COMMAND"}
		columnWidths = []int{7, 10, 4, 4, 8, 8, 12, 17, 9, 5, max(7, width-97)}
	}
	table.Rows = append(table.Rows, header)
	table.RowStyles[0] = ui.NewStyle(colorBackground, colorBlue, ui.ModifierBold)
	table.ColumnWidths = columnWidths
	commandWidth := columnWidths[len(columnWidths)-1]
	for rowOffset, entry := range entries[a.tableTop:end] {
		process := entry.Process
		commandLabel := process.Command
		pidLabel := fmt.Sprintf("%d", process.PID)
		if entry.Group != nil && !entry.Child {
			arrow := "▸"
			if a.expanded[entry.Group.Key] {
				arrow = "▾"
			}
			commandLabel = fmt.Sprintf("%s %s · %d processes", arrow, entry.Group.Name, len(entry.Group.Processes))
			pidLabel = fmt.Sprintf("%d×", len(entry.Group.Processes))
		} else if entry.Child {
			commandLabel = "  ↳ " + process.Command
		}
		command := truncate(sanitizeDisplayText(commandLabel), max(1, commandWidth-1))
		if a.zoom > 0 {
			command += "\n "
		}
		cpuCell := cpuUsageCell(process.CPU, tier > 0)
		memoryCell := memoryUsageCell(process.Memory, process.Resident)
		if a.tableTop+rowOffset == a.selected {
			cpuCell = selectedCPUCell(process.CPU, tier > 0)
			memoryCell = fmt.Sprintf("%4.1f%%  %5.2fG", process.Memory, float64(process.Resident)/float64(uint64(1)<<30))
		}
		user := sanitizeDisplayText(process.User)
		state := sanitizeDisplayText(process.State)
		row := []string{pidLabel, truncate(user, 8), formatBytes(process.Resident), cpuCell, memoryCell, formatCPUTime(process.CPUTime), state, command}
		if tier == 1 {
			row = []string{pidLabel, truncate(user, 10), fmt.Sprintf("%d", process.Priority), fmt.Sprintf("%d", process.Nice), formatBytes(process.Resident), cpuCell, memoryCell, formatCPUTime(process.CPUTime), state, command}
		} else if tier == 2 {
			row = []string{pidLabel, truncate(user, 10), fmt.Sprintf("%d", process.Priority), fmt.Sprintf("%d", process.Nice), formatBytes(process.Virtual), formatBytes(process.Resident), cpuCell, memoryCell, formatCPUTime(process.CPUTime), state, command}
		}
		table.Rows = append(table.Rows, row)
		if entry.Group != nil && !entry.Child {
			table.RowStyles[len(table.Rows)-1] = ui.NewStyle(colorText, colorPanelSoft, ui.ModifierBold)
		}
	}
	return table
}

func (a *monitorApp) sortLabel() string {
	switch a.sortBy {
	case sortMemory:
		return "MEMORY ↓"
	case sortTime:
		return "TIME ↓"
	case sortPID:
		return "PID ↑"
	default:
		return "CPU ↓"
	}
}

func (a *monitorApp) searchModal(w, h int) []ui.Drawable {
	modal := widgets.NewParagraph()
	block(&modal.Block, "FILTER PROCESSES")
	modal.BorderStyle = ui.NewStyle(colorCyan)
	modal.Text = "Type a command, user, or PID"
	modal.TextStyle = ui.NewStyle(colorText)
	modal.TitleBottomRight = " Enter apply · Esc clear "
	modal.TitleBottomStyle = ui.NewStyle(colorMuted)
	modalWidth := min(64, w-8)
	x, y := (w-modalWidth)/2, (h-7)/2
	modal.SetRect(x, y, x+modalWidth, y+7)
	a.input.Placeholder = "e.g. firefox"
	a.input.Border = false
	a.input.BackgroundColor = colorPanelSoft
	a.input.TextStyle = ui.NewStyle(colorText, colorPanelSoft)
	a.input.CursorStyle = ui.NewStyle(colorBackground, colorCyan)
	a.input.SetRect(x+3, y+3, x+modalWidth-3, y+5)
	return []ui.Drawable{modal, a.input}
}

func (a *monitorApp) confirmModal(w, h int) ui.Drawable {
	entry := a.selectedEntry()
	text := "The process is no longer available."
	if entry != nil && entry.Group != nil && !entry.Child {
		text = fmt.Sprintf("Send SIGTERM to %d processes in %s?\n\n[y / Enter] confirm    [n / Esc] cancel", len(entry.Group.Processes), sanitizeDisplayText(entry.Group.Name))
	} else if entry != nil {
		text = fmt.Sprintf("Send SIGTERM to PID %d?\n\n%s\n\n[y / Enter] confirm    [n / Esc] cancel", entry.Process.PID, truncate(sanitizeDisplayText(entry.Process.Command), 60))
	}
	modal := widgets.NewParagraph()
	block(&modal.Block, "CONFIRM TERMINATE")
	modal.BorderStyle = ui.NewStyle(colorRed)
	modal.TitleStyle = ui.NewStyle(colorRed, colorPanel, ui.ModifierBold)
	modal.Text = text
	modal.TextStyle = ui.NewStyle(colorText)
	modal.TextAlignment = ui.AlignCenter
	modal.VerticalAlignment = ui.AlignMiddle
	modalWidth := min(70, w-8)
	x, y := (w-modalWidth)/2, (h-10)/2
	modal.SetRect(x, y, x+modalWidth, y+10)
	return modal
}

func (a *monitorApp) helpModal(w, h int) ui.Drawable {
	modal := widgets.NewParagraph()
	block(&modal.Block, "KEYBOARD HELP")
	modal.BorderStyle = ui.NewStyle(colorBlue)
	modal.TextStyle = ui.NewStyle(colorText)
	actionHelp := "  Read-only mode (use --allow-terminate to enable SIGTERM)"
	if a.allowTerminate {
		actionHelp = "  F9 / K Send SIGTERM (asks first)"
	}
	modal.Text = "[NAVIGATION](fg:cyan,mod:bold)\n  ↑ / k, ↓ / j       Select row\n  PgUp / PgDn        Jump 10 rows\n  Home / End         First / last row\n\n[READABILITY](fg:cyan,mod:bold)\n  f Freeze / resume row order (metrics stay live)\n  + / - Comfortable / compact rows\n  0 Reset row density\n\n[APPS VIEW](fg:cyan,mod:bold)\n  g Toggle grouped applications\n  Enter Expand / collapse selected app\n\n[SORT & FILTER](fg:cyan,mod:bold)\n  p CPU   m Memory   t Time   n PID\n  / Filter by command, user, or PID\n\n[ACTIONS](fg:cyan,mod:bold)\n  F5 / r Refresh now\n" + actionHelp + "\n  q Quit\n\n[Esc / F1](fg:grey) close help"
	modalWidth, modalHeight := min(66, w-8), min(28, h-4)
	x, y := (w-modalWidth)/2, (h-modalHeight)/2
	modal.SetRect(x, y, x+modalWidth, y+modalHeight)
	return modal
}

func (a *monitorApp) handleClick(event ui.Event) {
	mouse, ok := event.Payload.(ui.Mouse)
	if !ok || a.table == nil {
		return
	}
	point := image.Pt(mouse.X, mouse.Y)
	if !point.In(a.table.Inner) {
		return
	}
	row := mouse.Y - a.table.Inner.Min.Y - a.tableRowOffset
	if row < 0 {
		return
	}
	position := row % a.tableRowStride
	if a.table.RowSeparator && position == a.tableRowStride-1 {
		return
	}
	index := a.tableTop + row/a.tableRowStride
	if index >= 0 && index < len(a.entries()) {
		a.selected = index
	}
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}

func coreUsageText(cores []CPUCoreUsage, width, maxRows int) (string, int) {
	if len(cores) == 0 {
		return "[waiting for next sample](fg:grey)", 1
	}
	const tokenWidth = 9
	perRow := max(1, width/tokenWidth)
	capacity := max(1, perRow*max(1, maxRows))
	displayed := len(cores)
	hidden := 0
	if displayed > capacity {
		displayed = max(0, capacity-1)
		hidden = len(cores) - displayed
	}

	tokens := make([]string, 0, min(len(cores), capacity))
	for _, core := range cores[:displayed] {
		value := max(0.0, min(100.0, core.Percent))
		tokens = append(tokens, fmt.Sprintf("[C%d](fg:grey)[ %3.0f%%](fg:%s,mod:bold)", core.ID, value, coreHeatColor(value)))
	}
	if hidden > 0 {
		tokens = append(tokens, fmt.Sprintf("[+%d more](fg:grey)", hidden))
	}

	var rows []string
	for start := 0; start < len(tokens); start += perRow {
		end := min(len(tokens), start+perRow)
		rows = append(rows, strings.Join(tokens[start:end], " "))
	}
	return strings.Join(rows, "\n"), max(1, len(rows))
}

func coreHeatColor(value float64) string {
	switch {
	case value >= 85:
		return "crimson"
	case value >= 60:
		return "orange"
	case value >= 25:
		return "yellow"
	case value >= 1:
		return "skyblue"
	default:
		return "grey"
	}
}

func appendHistory(history []float64, value float64) []float64 {
	const historyLimit = 120
	history = append(history, value)
	if len(history) > historyLimit {
		history = history[len(history)-historyLimit:]
	}
	return history
}

func ratePanel(title, firstTitle, secondTitle string, firstData, secondData []float64, firstColor, secondColor ui.Color) *widgets.SparklineGroup {
	first := widgets.NewSparkline()
	first.Title = firstTitle
	first.TitleStyle = ui.NewStyle(firstColor, colorPanel, ui.ModifierBold)
	first.LineColor = firstColor
	first.BackgroundColor = colorPanel
	first.Data = firstData

	second := widgets.NewSparkline()
	second.Title = secondTitle
	second.TitleStyle = ui.NewStyle(secondColor, colorPanel, ui.ModifierBold)
	second.LineColor = secondColor
	second.BackgroundColor = colorPanel
	second.Data = secondData

	group := widgets.NewSparklineGroup(first, second)
	block(&group.Block, title)
	return group
}

func formatRate(bytesPerSecond float64) string {
	if bytesPerSecond >= 1024*1024*1024 {
		return fmt.Sprintf("%.1fG/s", bytesPerSecond/(1024*1024*1024))
	}
	if bytesPerSecond >= 1024*1024 {
		return fmt.Sprintf("%.1fM/s", bytesPerSecond/(1024*1024))
	}
	if bytesPerSecond >= 1024 {
		return fmt.Sprintf("%.0fK/s", bytesPerSecond/1024)
	}
	return fmt.Sprintf("%.0fB/s", bytesPerSecond)
}

func cpuUsageCell(value float64, withBar bool) string {
	color := cpuHeatColor(value)
	if !withBar {
		return fmt.Sprintf("[%5.1f](fg:%s,mod:bold)", value, color)
	}
	filled := (clampPercent(value) + 19) / 20
	bar := strings.Repeat("■", filled)
	empty := strings.Repeat("·", 5-filled)
	return fmt.Sprintf("[%s](fg:%s)[%s](fg:darkgrey)[ %4.1f](fg:%s,mod:bold)", bar, color, empty, value, color)
}

func selectedCPUCell(value float64, withBar bool) string {
	if !withBar {
		return fmt.Sprintf("%5.1f", value)
	}
	filled := (clampPercent(value) + 19) / 20
	return fmt.Sprintf("%s%s %4.1f", strings.Repeat("■", filled), strings.Repeat("·", 5-filled), value)
}

func memoryUsageCell(percentage float64, bytes uint64) string {
	color := memoryHeatColor(percentage)
	gib := float64(bytes) / float64(uint64(1)<<30)
	return fmt.Sprintf("[%4.1f%%](fg:%s,mod:bold)[ %5.2fG](fg:%s)", percentage, color, gib, color)
}

func cpuHeatColor(value float64) string {
	switch {
	case value >= 30:
		return "crimson"
	case value >= 15:
		return "orange"
	case value >= 5:
		return "yellow"
	case value >= 1:
		return "skyblue"
	default:
		return "grey"
	}
}

func memoryHeatColor(value float64) string {
	switch {
	case value >= 10:
		return "crimson"
	case value >= 5:
		return "orange"
	case value >= 2:
		return "yellow"
	case value >= 0.5:
		return "green"
	default:
		return "grey"
	}
}

func clampPercent(value float64) int { return max(0, min(100, int(value+0.5))) }

func formatUptime(value time.Duration) string {
	total := int64(value.Seconds())
	days, hours := total/86400, (total/3600)%24
	minutes := (total / 60) % 60
	if days > 0 {
		return fmt.Sprintf("%dd %02d:%02d", days, hours, minutes)
	}
	return fmt.Sprintf("%02d:%02d", hours, minutes)
}

func truncate(value string, width int) string {
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width < 2 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}

func sanitizeDisplayText(value string) string {
	var result strings.Builder
	result.Grow(len(value))
	for _, character := range value {
		switch {
		case character == '[':
			// gotui treats ASCII square brackets as the start of style markup.
			result.WriteRune('［')
		case character == ']':
			result.WriteRune('］')
		case character == '\n' || character == '\r' || character == '\t':
			result.WriteByte(' ')
		case unicode.IsControl(character) || unicode.In(character, unicode.Cf):
			// Strip terminal controls and invisible directional formatting.
			continue
		default:
			result.WriteRune(character)
		}
	}
	return result.String()
}
