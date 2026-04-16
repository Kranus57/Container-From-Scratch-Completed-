package main

import (
	"archive/tar"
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

func imageBuild() error {
	fs := flag.NewFlagSet("image build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	name := fs.String("t", "", "image name")
	dockerfile := fs.String("f", "", "Dockerfile path")
	fs.Usage = usage

	if err := fs.Parse(os.Args[3:]); err != nil {
		usage()
	}

	if fs.NArg() != 1 {
		usage()
	}

	context := fs.Arg(0)
	if *name == "" {
		usage()
	}

	if err := ensureImageStore(); err != nil {
		return err
	}

	if _, err := os.Stat(context); err != nil {
		return fmt.Errorf("build context not found: %w", err)
	}

	rootfsDir := ""
	meta := ImageMeta{Name: *name, Created: time.Now()}

	if *dockerfile != "" {
		if !filepath.IsAbs(*dockerfile) {
			*dockerfile = filepath.Join(context, *dockerfile)
		}
		rootfsDir = buildFromDockerfile(context, *dockerfile, &meta)
		defer os.RemoveAll(rootfsDir)
	} else {
		rootfsDir = context
	}

	dest := filepath.Join(imagesDir, *name+".tar")
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()

	tw := tar.NewWriter(f)
	defer tw.Close()

	if err := tarDirectory(rootfsDir, tw); err != nil {
		return err
	}

	if err := saveJSON(filepath.Join(imagesDir, *name+".json"), meta); err != nil {
		return err
	}

	fmt.Printf("built image %q as %s\n", *name, dest)
	return nil
}

func buildFromDockerfile(context, dockerfile string, meta *ImageMeta) string {
	data, err := os.ReadFile(dockerfile)
	if err != nil {
		fatal(err)
	}

	lines := []string{}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}

	if len(lines) == 0 || !strings.HasPrefix(strings.ToUpper(lines[0]), "FROM ") {
		fatal(errors.New("Dockerfile must start with FROM <image>"))
	}

	parts := strings.Fields(lines[0])
	if len(parts) < 2 {
		fatal(errors.New("FROM must specify a base image"))
	}

	baseImage := parts[1]
	baseTar := filepath.Join(imagesDir, baseImage+".tar")
	if _, err := os.Stat(baseTar); err != nil {
		fatal(fmt.Errorf("base image %q not found", baseImage))
	}

	rootfsDir := filepath.Join(os.TempDir(), "gocontainer-build", strconv.FormatInt(time.Now().UnixNano(), 10))
	if err := ensureDir(rootfsDir); err != nil {
		fatal(err)
	}

	if err := extractTar(baseTar, rootfsDir); err != nil {
		fatal(err)
	}

	meta.Base = baseImage
	meta.Dockerfile = lines

	for _, line := range lines[1:] {
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		switch strings.ToUpper(parts[0]) {
		case "COPY":
			if len(parts) != 3 {
				fatal(fmt.Errorf("COPY requires source and destination: %s", line))
			}
			src := filepath.Join(context, parts[1])
			dst := filepath.Join(rootfsDir, strings.TrimPrefix(parts[2], "/"))
			copyTree(src, dst)
		case "RUN":
			if len(parts) < 2 {
				fatal(fmt.Errorf("RUN requires a command: %s", line))
			}
			cmd := strings.Join(parts[1:], " ")
			if err := runInRootfs(rootfsDir, cmd); err != nil {
				fatal(fmt.Errorf("RUN failed: %w", err))
			}
		default:
			fatal(fmt.Errorf("unsupported Dockerfile instruction: %s", parts[0]))
		}
	}

	return rootfsDir
}

func runInRootfs(rootfs, command string) error {
	procMount := filepath.Join(rootfs, "proc")
	if err := os.MkdirAll(procMount, 0555); err != nil {
		return err
	}
	if err := syscall.Mount("proc", procMount, "proc", 0, ""); err != nil {
		return err
	}
	defer syscall.Unmount(procMount, 0)

	cmd := exec.Command("/bin/sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Chroot: rootfs}
	cmd.Dir = "/"
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "PATH=/bin:/usr/bin")
	return cmd.Run()
}

func imageList() error {
	if err := ensureImageStore(); err != nil {
		return err
	}

	files, err := os.ReadDir(imagesDir)
	if err != nil {
		return err
	}

	fmt.Println("Available images:")
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".tar") {
			continue
		}
		fmt.Printf("  %s\n", strings.TrimSuffix(file.Name(), ".tar"))
	}
	return nil
}

func imageRemove() error {
	if len(os.Args) != 4 {
		usage()
	}

	name := os.Args[3]
	if err := ensureImageStore(); err != nil {
		return err
	}

	if err := os.Remove(filepath.Join(imagesDir, name+".tar")); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(imagesDir, name+".json"))
	fmt.Printf("removed image %q\n", name)
	return nil
}

func imageExport() error {
	if len(os.Args) != 5 {
		usage()
	}

	name := os.Args[3]
	destPath := os.Args[4]

	srcPath := filepath.Join(imagesDir, name+".tar")
	if _, err := os.Stat(srcPath); err != nil {
		return fmt.Errorf("image %q not found", name)
	}

	copyFile(srcPath, destPath)
	fmt.Printf("exported image %q to %s\n", name, destPath)
	return nil
}

func imageImport() error {
	if len(os.Args) != 5 {
		usage()
	}

	name := os.Args[3]
	srcPath := os.Args[4]

	if _, err := os.Stat(srcPath); err != nil {
		return fmt.Errorf("archive %q not found", srcPath)
	}

	if err := ensureImageStore(); err != nil {
		return err
	}

	destPath := filepath.Join(imagesDir, name+".tar")
	copyFile(srcPath, destPath)
	fmt.Printf("imported image %q from %s\n", name, srcPath)
	return nil
}

func imageInspect() error {
	if len(os.Args) != 4 {
		usage()
	}

	metaPath := filepath.Join(imagesDir, os.Args[3]+".json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}
