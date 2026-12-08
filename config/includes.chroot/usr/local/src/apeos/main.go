package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		runTUI(0)
		return
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "tui":
		tab := 0
		if len(args) > 0 {
			switch args[0] {
			case "ws", "workspaces":
				tab = 1
			case "timer", "chrono":
				tab = 2
			case "clip", "clipboard":
				tab = 3
			case "help", "keys":
				tab = 4
			}
		}
		runTUI(tab)
	case "ws":
		runTUI(1)
	case "workspaces":
		cmdWorkspacesStream()
	case "ip":
		cmdIP(args)
	case "vpn":
		cmdVPN(args)
	case "target":
		cmdTarget(args)
	case "timer":
		cmdTimer(args)
	case "clipd":
		cmdClipDaemon()
	case "clip":
		cmdClipRofi(args)
	case "zoom":
		cmdZoom(args)
	case "lock":
		cmdLock()
	case "scratchpad":
		cmdScratchpad()
	case "todo":
		cmdTodo(args)
	case "night":
		cmdNight()
	case "kb":
		cmdKB(args)
	case "dnd":
		cmdDND()
	case "update":
		cmdUpdate()
	case "picom":
		cmdPicom()
	case "polybar":
		cmdPolybar()
	case "power-menu":
		cmdPowerMenu()
	case "cyber-menu":
		cmdCyberMenu()
	case "cheatsheet":
		cmdCheatsheet()
	case "info":
		cmdInfo()
	case "doctor":
		cmdDoctor()
	default:
		fmt.Fprintf(os.Stderr, "Usage: apeos [tui|ws|workspaces|todo|ip|vpn|target|timer|clip|clipd|zoom|lock|scratchpad|night|kb|dnd|update|picom|polybar|power-menu|cyber-menu|cheatsheet|info|doctor]\n")
		os.Exit(1)
	}
}
