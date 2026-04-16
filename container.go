package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type stringSlice []string

func (s *stringSlice) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSlice) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func containerCreate() error {
	if len(os.Args) < 6 {
		usage()
	}

	fs := flag.NewFlagSet("container create", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	name := fs.String("name", "", "container name")
	image := fs.String("t", "", "image name")
	netMode := fs.String("net", "bridge", "network mode")
	var publish stringSlice
	fs.Var(&publish, "publish", "publish host:container")
	cow := fs.Bool("cow", false, "use copy-on-write overlay")
	command := fs.String("cmd", "", "command to run")
	fs.Usage = usage

	if err := fs.Parse(os.Args[3:]); err != nil {
		usage()
	}

	cmdParts := []string{}
	if *command != "" {
		cmdParts = append(cmdParts, *command)
	} else if fs.NArg() > 0 {
		cmdParts = append(cmdParts, fs.Args()...)
	}

	if *name == "" || *image == "" {
		usage()
	}

	if err := ensureContainerStore(); err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(imagesDir, *image+".tar")); err != nil {
		return fmt.Errorf("image %q not found", *image)
	}

	if *netMode != "bridge" && *netMode != "host" {
		return fmt.Errorf("unsupported network mode %q", *netMode)
	}

	containerPath := filepath.Join(containersDir, *name)
	if _, err := os.Stat(containerPath); err == nil {
		return fmt.Errorf("container %q already exists", *name)
	}

	if err := ensureDir(containerPath); err != nil {
		return err
	}

	rootfsPath := filepath.Join(containerPath, "rootfs")
	if err := ensureDir(rootfsPath); err != nil {
		return err
	}

	if err := extractTar(filepath.Join(imagesDir, *image+".tar"), rootfsPath); err != nil {
		return err
	}

	meta := ContainerMeta{
		Name:    *name,
		Image:   *image,
		Created: time.Now(),
		State:   "created",
		Net:     *netMode,
		Cmd:     cmdParts,
		Publish: publish,
		COW:     *cow,
	}

	if len(meta.Cmd) == 0 {
		meta.Cmd = []string{"/bin/sh"}
	}

	if err := saveJSON(filepath.Join(containerPath, "config.json"), meta); err != nil {
		return err
	}

	fmt.Printf("created container %q from image %q\n", *name, *image)
	return nil
}

func containerList() error {
	if err := ensureContainerStore(); err != nil {
		return err
	}

	files, err := os.ReadDir(containersDir)
	if err != nil {
		return err
	}

	fmt.Println("Containers:")
	for _, file := range files {
		if !file.IsDir() {
			continue
		}
		meta, err := loadContainerMeta(file.Name())
		if err != nil {
			fmt.Printf("  %s (error: %v)\n", file.Name(), err)
			continue
		}
		fmt.Printf("  %s %s pid=%d image=%s\n", meta.Name, meta.State, meta.Pid, meta.Image)
	}
	return nil
}

func containerInspect() error {
	if len(os.Args) != 4 {
		usage()
	}

	meta, err := loadContainerMeta(os.Args[3])
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func containerStart() error {
	if len(os.Args) != 4 {
		usage()
	}

	name := os.Args[3]
	meta, err := loadContainerMeta(name)
	if err != nil {
		return err
	}

	if meta.State == "running" {
		return fmt.Errorf("container %q is already running", name)
	}

	if meta.Net != "host" && len(meta.Publish) > 0 {
		return errors.New("port publishing only supported with --net host")
	}

	containerPath := filepath.Join(containersDir, name)
	cmdArgs := []string{"child", containerPath}
	cmdArgs = append(cmdArgs, meta.Cmd...)

	cmd := exec.Command("/proc/self/exe", cmdArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cloneFlags := syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS | syscall.CLONE_NEWIPC
	if meta.Net != "host" {
		cloneFlags |= syscall.CLONE_NEWNET
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:   uintptr(cloneFlags),
		Unshareflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWIPC,
	}

	fmt.Printf("[parent] starting container %q\n", name)
	if err := cmd.Start(); err != nil {
		return err
	}

	meta.State = "running"
	meta.Pid = cmd.Process.Pid
	if err := saveJSON(filepath.Join(containerPath, "config.json"), meta); err != nil {
		return err
	}

	go func() {
		_ = cmd.Wait()
		meta.State = "exited"
		meta.Pid = 0
		_ = saveJSON(filepath.Join(containerPath, "config.json"), meta)
	}()

	fmt.Printf("container %q started pid=%d\n", name, cmd.Process.Pid)
	return nil
}

func containerStop() error {
	if len(os.Args) != 4 {
		usage()
	}

	name := os.Args[3]
	meta, err := loadContainerMeta(name)
	if err != nil {
		return err
	}

	if meta.State != "running" {
		return fmt.Errorf("container %q is not running", name)
	}

	if err := syscall.Kill(meta.Pid, syscall.SIGTERM); err != nil {
		return err
	}
	meta.State = "exited"
	meta.Pid = 0
	if err := saveJSON(filepath.Join(containersDir, name, "config.json"), meta); err != nil {
		return err
	}
	fmt.Printf("stopped container %q\n", name)
	return nil
}

func containerRemove() error {
	if len(os.Args) != 4 {
		usage()
	}

	name := os.Args[3]
	meta, err := loadContainerMeta(name)
	if err != nil {
		return err
	}

	if meta.State == "running" {
		return fmt.Errorf("container %q is running, stop it first", name)
	}

	containerPath := filepath.Join(containersDir, name)
	if err := os.RemoveAll(containerPath); err != nil {
		return err
	}
	fmt.Printf("removed container %q\n", name)
	return nil
}

func containerExec() error {
	if len(os.Args) < 5 {
		usage()
	}

	name := os.Args[3]
	command := os.Args[4]
	args := os.Args[5:]

	meta, err := loadContainerMeta(name)
	if err != nil {
		return err
	}

	if meta.State != "running" {
		return fmt.Errorf("container %q is not running", name)
	}

	nsenterPath, err := exec.LookPath("nsenter")
	if err != nil {
		return errors.New("nsenter is required for container exec; install util-linux or use host tools")
	}

	nsArgs := []string{"--target", strconv.Itoa(meta.Pid), "--mount", "--uts", "--ipc", "--net", "--pid", "--", command}
	nsArgs = append(nsArgs, args...)

	cmd := exec.Command(nsenterPath, nsArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	return nil
}
