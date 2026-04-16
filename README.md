# Gilang Container System

A minimal Docker-like container system built from scratch in Go.
This runtime now supports image metadata, Dockerfile builds, persistent containers, `exec`, and port publishing metadata.

## Features

- `image build` from a rootfs or a Dockerfile
- local image store under `images/`
- image inspect, remove, export, import
- persistent containers under `containers/`
- `container create`, `container ls`, `container inspect`, `container start`, `container stop`, `container rm`, `container exec`
- ephemeral `run` for one-shot containers
- optional overlay-backed copy-on-write containers with `--cow`
- network mode support: `bridge` or `host`
- port publishing metadata with `--publish host:container` on host-network containers

## Build the runtime

```bash
cd /home/dictator_mousam/Documents/OS
go build -o gocontainer main.go
```

## Build the sample root filesystem

```bash
./scripts/build-rootfs.sh
```

This creates `rootfs/bin/hello`.

## Image commands

Build a tar image from a root filesystem:

```bash
sudo ./gocontainer image build -t gilang-demo rootfs
```

Build from a Dockerfile:

```bash
sudo ./gocontainer image build -t gilang-demo -f Dockerfile .
```

List stored images:

```bash
sudo ./gocontainer image ls
```

Inspect image metadata:

```bash
sudo ./gocontainer image inspect gilang-demo
```

Remove an image:

```bash
sudo ./gocontainer image rm gilang-demo
```

Export and import images:

```bash
sudo ./gocontainer image export gilang-demo gilang-demo.tar
sudo ./gocontainer image import gilang-demo gilang-demo.tar
```

## Container lifecycle commands

Create a persistent container from an image:

```bash
sudo ./gocontainer container create --name mydemo -t gilang-demo --cow /bin/hello
```

Start the created container:

```bash
sudo ./gocontainer container start mydemo
```

List containers:

```bash
sudo ./gocontainer container ls
```

Inspect a container:

```bash
sudo ./gocontainer container inspect mydemo
```

Execute a command inside a running container:

```bash
sudo ./gocontainer container exec mydemo /bin/ps
```

Stop a running container:

```bash
sudo ./gocontainer container stop mydemo
```

Remove a stopped container:

```bash
sudo ./gocontainer container rm mydemo
```

## Ephemeral run

Run a command directly from an image without creating a persistent container:

```bash
sudo ./gocontainer run gilang-demo /bin/hello
```

## Notes

- `--cow` enables overlay-backed copy-on-write for container state.
- `--net host` uses the host network namespace and enables published ports to work directly.
- `--net bridge` creates an isolated network namespace, but host port publishing is not supported in this simple runtime.
- `container exec` uses `nsenter`, so install `util-linux` or equivalent if it is missing.
- This system is still minimal, but it now supports core image and container lifecycle operations similar to Docker.
- `sudo` is required for namespace creation, chroot, mounts, overlay support, and `nsenter` operations.
