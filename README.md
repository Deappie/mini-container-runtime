# mini

A minimal container runtime in Go. Linux only, root required, cgroup v2.

Isolation: UTS, PID, mount, IPC and network namespaces, `pivot_root`, an overlayfs copy-on-write layer, and a minimal `/dev`.
Limits (fixed in `cgroup.go`): 64 MiB memory, 20 processes, 50% of one CPU.

## Run

```sh
go build -o mini .

# get an Alpine rootfs tarball (not checked in)
docker export $(docker create alpine) -o alpine.tar

mkdir alpine && tar xf alpine.tar -C alpine

sudo ./mini run ./alpine /bin/sh
```

Usage: `mini run <rootfs> <command> [args...]`

Writes land in a per-container overlay and are discarded on exit. The rootfs is never modified.
