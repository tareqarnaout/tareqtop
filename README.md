# TareqTop

A polished, keyboard-first Linux process manager inspired by `htop`, built with [gotui v5](https://github.com/metaspartan/gotui).

It reads live metrics directly from Linux `/proc`; no daemon or elevated privileges are required for monitoring. The dashboard includes CPU and memory meters plus independent Disk I/O and Network receive/send sparklines.

## Run

R equires Go 1.24 or newer.

```sh
go run .
```

## Controls

| Key | Action |
| --- | --- |
| `j` / `k`, arrows, mouse wheel | Move through processes |
| `Page Up` / `Page Down`, `Home` / `End` | Jump through the process list |
| `p` | Sort by CPU usage |
| `m` | Sort by resident memory |
| `t` | Sort by accumulated CPU time |
| `n` | Sort by PID |
| `g` | Toggle grouped application view |
| `Enter` | Expand or collapse an application group |
| `f` | Freeze or resume process row ordering (metrics remain live) |
| `+` / `-` | Increase or decrease process row density |
| `0` | Reset process row density |
| `/` | Filter by command, user, or PID |
| `Esc` | Clear the active filter |
| `F5` / `r` | Refresh immediately |
| `F9` / `K` | Send SIGTERM after confirmation |
| `q` | Quit |

Process termination is limited by the permissions of the user running TareqTop. The full dashboard requires a terminal of at least 78×28.

The zoom controls change the table's row density inside TareqTop. Terminal font-size zoom remains controlled by your terminal emulator.

## COPR

For a COPR SCM package connected to this GitHub repository, select
**Make SRPM** (`make_srpm`) as the SRPM build method. The
`.copr/Makefile` target creates the versioned source archive, vendors the Go
modules, and builds the SRPM. Using the `rpkg` method requires a separate
dist-git lookaside source archive and will fail for this repository.
