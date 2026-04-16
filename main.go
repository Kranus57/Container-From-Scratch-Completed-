package main

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const (
	imagesDir     = "images"
	containersDir = "containers"
)

type ImageMeta struct {
	Name       string    `json:"name"`
	Created    time.Time `json:"created"`
	Base       string    `json:"base,omitempty"`
	Dockerfile []string  `json:"dockerfile,omitempty"`
}

type ContainerMeta struct {
	Name    string    `json:"name"`
	Image   string    `json:"image"`
	Created time.Time `json:"created"`
	State   string    `json:"state"`
	Pid     int       `json:"pid,omitempty"`
	Net     string    `json:"net,omitempty"`
	Cmd     []string  `json:"cmd,omitempty"`
	Publish []string  `json:"publish,omitempty"`
	COW     bool      `json:"cow,omitempty"`
}

func ensureDir(path string) error {
	return os.MkdirAll(path, 0755)
}

func ensureImageStore() error {
	return ensureDir(imagesDir)
}

func ensureContainerStore() error {
	return ensureDir(containersDir)
}

func run() error {
	if len(os.Args) < 4 {
		usage()
	}

	image := os.Args[2]
	command := os.Args[3]
	args := os.Args[4:]

	if err := ensureImageStore(); err != nil {
		return err
	}

	tarPath := filepath.Join(imagesDir, image+".tar")
	if _, err := os.Stat(tarPath); err != nil {
		return fmt.Errorf("image %q not found", image)
	}

	tmpRoot := filepath.Join(os.TempDir(), "gocontainer", image, strconv.FormatInt(time.Now().UnixNano(), 10))
	tmpContainerPath := filepath.Join(tmpRoot, "container")
	rootfsPath := filepath.Join(tmpContainerPath, "rootfs")
	if err := os.MkdirAll(rootfsPath, 0755); err != nil {
		return err
	}
	defer os.RemoveAll(tmpRoot)

	if err := extractTar(tarPath, rootfsPath); err != nil {
		return err
	}

	cmd := exec.Command("/proc/self/exe", append([]string{"child", tmpContainerPath, command}, args...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:   syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS | syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC,
		Unshareflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWIPC,
	}

	fmt.Printf("[parent] starting container from image %q\n", image)
	if err := cmd.Run(); err != nil {
		return err
	}
	return nil
}

func child() error {
	if len(os.Args) < 4 {
		usage()
	}

	containerPath := os.Args[2]
	command := os.Args[3]
	args := os.Args[4:]

	rootfs := filepath.Join(containerPath, "rootfs")
	if _, err := os.Stat(rootfs); err != nil {
		return err
	}

	if err := syscall.Sethostname([]byte("gilang-container")); err != nil {
		return err
	}

	if err := mountProc(rootfs); err != nil {
		return err
	}

	if err := syscall.Chroot(rootfs); err != nil {
		return err
	}
	if err := os.Chdir("/"); err != nil {
		return err
	}

	cmd := exec.Command(command, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "PATH=/bin:/usr/bin")

	fmt.Printf("[container] running %s %v\n", command, args)
	if err := cmd.Run(); err != nil {
		return err
	}
	return nil
}

func mountProc(rootfs string) error {
	target := filepath.Join(rootfs, "proc")
	if err := os.MkdirAll(target, 0555); err != nil {
		return err
	}
	return syscall.Mount("proc", target, "proc", 0, "")
}

func tarDirectory(src string, tw *tar.Writer) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)

		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = rel

		if info.Mode()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			hdr.Linkname = linkTarget
		}

		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}

		if info.Mode().IsRegular() {
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			defer file.Close()
			if _, err := io.Copy(tw, file); err != nil {
				return err
			}
		}

		return nil
	})
}

func extractTar(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()

	tr := tar.NewReader(f)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		target := filepath.Join(dest, hdr.Name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			file, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(file, tr); err != nil {
				file.Close()
				return err
			}
			file.Close()
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported tar entry type: %c", hdr.Typeflag)
		}
	}
	return nil
}

func copyTree(src, dest string) {
	info, err := os.Stat(src)
	if err != nil {
		fatal(err)
	}

	if info.IsDir() {
		if err := ensureDir(dest); err != nil {
			fatal(err)
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			fatal(err)
		}
		for _, entry := range entries {
			copyTree(filepath.Join(src, entry.Name()), filepath.Join(dest, entry.Name()))
		}
		return
	}

	if err := ensureDir(filepath.Dir(dest)); err != nil {
		fatal(err)
	}
	copyFile(src, dest)
}

func copyFile(src, dest string) {
	sr, err := os.Open(src)
	if err != nil {
		fatal(err)
	}
	defer sr.Close()

	info, err := os.Stat(src)
	if err != nil {
		fatal(err)
	}

	d, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode())
	if err != nil {
		fatal(err)
	}
	defer d.Close()

	if _, err := io.Copy(d, sr); err != nil {
		fatal(err)
	}
}

func saveJSON(path string, value interface{}) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

func loadContainerMeta(name string) (*ContainerMeta, error) {
	path := filepath.Join(containersDir, name, "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var meta ContainerMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

func fatal(err error) {
	if err == nil {
		return
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	} else {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}
	os.Exit(1)
}
