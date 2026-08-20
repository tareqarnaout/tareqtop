<p align="center">
  <img src="https://img.shields.io/badge/THIS_PROJECT_WAS_VIBE_CODED-USING_CODEX-red?style=for-the-badge" alt="This project was vibe coded using Codex">
</p>

# TareqTop

A polished, keyboard-first Linux process manager inspired by `htop`, built with [gotui v5](https://github.com/metaspartan/gotui).

It reads live metrics directly from Linux `/proc`; no daemon or elevated privileges are required for monitoring. The dashboard includes CPU and memory meters plus independent Disk I/O and Network receive/send sparklines.

CPU activity is shown for each logical core, with aggregate usage in the panel title.

## Demo

![TareqTop process monitor demo](image.png)

## Install on Fedora

Fedora 43 or newer:

```sh
sudo dnf copr enable tareqarnaout/tareqtop
sudo dnf install tareqtop
```

## Install on Ubuntu or Debian

Once enabled, the signed APT repository publishes `amd64` packages:

```sh
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://tareqarnaout.github.io/tareqtop/tareqtop-archive-keyring.gpg | sudo tee /etc/apt/keyrings/tareqtop-archive-keyring.gpg >/dev/null
echo "deb [arch=amd64 signed-by=/etc/apt/keyrings/tareqtop-archive-keyring.gpg] https://tareqarnaout.github.io/tareqtop stable main" | sudo tee /etc/apt/sources.list.d/tareqtop.list
sudo apt update
sudo apt install tareqtop
```

Then launch it in read-only mode:

```sh
tareqtop
```

## Run

Requires Go 1.25 or newer.

```sh
go run .
```

TareqTop starts in read-only mode. To explicitly enable its confirmed SIGTERM
action:

```sh
go run . --allow-terminate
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
| `F9` / `K` | Send SIGTERM after confirmation when started with `--allow-terminate` |
| `q` | Quit |

Process termination is limited by the permissions of the user running TareqTop. The full dashboard requires a terminal of at least 78×28.

The zoom controls change the table's row density inside TareqTop. Terminal font-size zoom remains controlled by your terminal emulator.

## Production safety

- Run TareqTop as an unprivileged account. Root is not needed for normal
  monitoring and can expose information from every process.
- The default read-only mode cannot signal processes. Use
  `--allow-terminate` only during intentional administrative sessions.
- Process text is sanitized before terminal rendering, and reads of
  process-controlled `/proc` files are bounded.
- TareqTop does not inspect process environment variables; Flatpak grouping
  uses the non-secret `.flatpak-info` metadata file.
- When termination is enabled, TareqTop uses Linux pidfds and verifies process
  start time before signaling, preventing PID-reuse mistakes.

## COPR

For a COPR SCM package connected to this GitHub repository, select
**Make SRPM** (`make_srpm`) as the SRPM build method. The
`.copr/Makefile` target creates the versioned source archive, vendors the Go
modules, and builds the SRPM. Using the `rpkg` method requires a separate
dist-git lookaside source archive and will fail for this repository.

Enable Fedora 43 and newer COPR chroots. Fedora 42 only provides Go 1.24,
while TareqTop's security-fixed dependencies require Go 1.25 or newer.

## Publishing the APT repository

The `Publish APT repository` GitHub Actions workflow builds a Debian package,
creates signed APT metadata, and deploys the repository to GitHub Pages when a
version tag such as `v0.1.0` is pushed.

Before the first release:

1. Create a dedicated GPG signing key for the repository.
2. Add its ASCII-armored private key as the repository secret
   `APT_GPG_PRIVATE_KEY`.
3. Add its passphrase as `APT_GPG_PASSPHRASE` (an empty secret is supported for
   an unprotected CI-only key).
4. In GitHub repository settings, set Pages **Source** to **GitHub Actions**.
5. Push a matching release tag, for example `git tag v0.1.0` followed by
   `git push origin v0.1.0`.

The public key is exported by the workflow and served alongside the repository;
never commit the private signing key.
