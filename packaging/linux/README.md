# TANK Relay Linux release package

This directory is the source for the standalone AMD64 and ARM64 Linux release
archives. It builds the TANK Relay manager and the matching Arman VPN Core as
static Linux binaries. The package installer supports Ubuntu Server 22.04,
24.04, and 26.04 on AMD64 or ARM64. It needs systemd, `ca-certificates`,
standard account/util-linux tools, and `iproute2`; it does not install a Go
runtime.

Use the architecture-matched archive on one of the three supported Ubuntu
releases. Ubuntu 24.04.5 under WSL2 on AMD64 is the package lifecycle host. The
three Ubuntu OS gate values are also checked using staged `os-release` files.
Native Ubuntu Server runtime and native ARM64 installation have not been
validated; see [the Phase 6 report](../../reports/PHASE6-REPORT.md).

The package starts with no enabled countries. Country listeners bind only to
loopback. The one-use account upload portal starts only when an administrator
runs `sudo tankrelay accounts add` in the foreground.
