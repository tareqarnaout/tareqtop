package main

import (
	"flag"
	"log"
	"os"
	"time"
	"unicode/utf8"

	ui "github.com/metaspartan/gotui/v5"
)

func main() {
	allowTerminate := flag.Bool("allow-terminate", false, "allow sending SIGTERM to selected processes")
	flag.Parse()

	if err := ui.Init(); err != nil {
		log.Fatalf("failed to initialize gotui: %v", err)
	}
	defer ui.Close()

	app := newMonitorApp()
	app.allowTerminate = *allowTerminate
	app.refresh()
	if os.Geteuid() == 0 {
		app.status = "Warning: running as root; an unprivileged account is safer"
	}
	app.render()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	events := ui.PollEvents()
	for {
		select {
		case <-ticker.C:
			app.refresh()
			app.render()
		case event, ok := <-events:
			if !ok {
				return
			}
			if app.searching {
				switch event.ID {
				case "<Escape>":
					app.searching = false
					app.query = ""
				case "<Enter>":
					app.searching = false
					app.query = app.input.Text
					app.selected = 0
				case "<Backspace>":
					app.input.Backspace()
					app.query = app.input.Text
				case "<Left>":
					app.input.MoveCursorLeft()
				case "<Right>":
					app.input.MoveCursorRight()
				default:
					if utf8.RuneCountInString(event.ID) == 1 {
						r, _ := utf8.DecodeRuneInString(event.ID)
						app.input.InsertRune(r)
						app.query = app.input.Text
					}
				}
				app.render()
				continue
			}
			if app.confirming {
				switch event.ID {
				case "y", "Y", "<Enter>":
					app.terminateSelected()
				case "n", "N", "<Escape>", "q":
					app.confirming = false
				}
				app.render()
				continue
			}
			if app.helping {
				switch event.ID {
				case "<F1>", "<Escape>", "q":
					app.helping = false
				}
				app.render()
				continue
			}

			switch event.ID {
			case "q", "<C-c>":
				return
			case "j", "<Down>":
				app.move(1)
			case "k", "<Up>":
				app.move(-1)
			case "<PageDown>":
				app.move(10)
			case "<PageUp>":
				app.move(-10)
			case "<Home>":
				app.selected = 0
			case "<End>":
				app.selected = max(0, len(app.entries())-1)
			case "p", "P":
				app.setSort(sortCPU)
			case "m", "M":
				app.setSort(sortMemory)
			case "t", "T":
				app.setSort(sortTime)
			case "n", "N":
				app.setSort(sortPID)
			case "g", "G":
				app.toggleGrouping()
			case "f", "F":
				app.toggleFreeze()
			case "+", "=":
				app.adjustZoom(1)
			case "-", "_":
				app.adjustZoom(-1)
			case "0":
				app.zoom = 0
				app.status = "Density: normal"
			case "<Enter>":
				app.toggleExpanded()
			case "/":
				app.beginSearch()
			case "<Escape>":
				app.query = ""
				app.input.Text = ""
			case "<F9>", "K":
				app.beginTerminate()
			case "<F1>":
				app.helping = true
			case "r", "<F5>":
				app.refresh()
			case "<MouseWheelUp>":
				app.move(-3)
			case "<MouseWheelDown>":
				app.move(3)
			case "<MouseLeft>":
				app.handleClick(event)
			}
			app.render()
		}
	}
}
