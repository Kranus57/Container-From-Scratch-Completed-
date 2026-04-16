package main

import (
	"fmt"
	"os"
)

func main() {
	if err := runCLI(os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	if len(args) < 2 {
		usage()
		return nil
	}

	switch args[1] {
	case "run":
		return run()
	case "child":
		return child()
	case "image":
		return imageCommand()
	case "container":
		return containerCommand()
	default:
		usage()
	}
	return nil
}

func usage() {
	fmt.Fprintf(os.Stderr, "usage:\n")
	fmt.Fprintf(os.Stderr, "  %s image build -t <name> <rootfs-dir>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s image build -t <name> -f <Dockerfile> <context-dir>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s image ls\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s image rm <name>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s image export <name> <output.tar>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s image import <name> <input.tar>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s image inspect <name>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s container create --name <name> -t <image> [--net host|bridge] [--publish host:container] [--cow] [--] <command> [args...]\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s container ls\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s container inspect <name>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s container start <name>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s container stop <name>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s container rm <name>\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s container exec <name> <command> [args...]\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "  %s run <image-name> <command> [args...]\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "example: sudo %s image build -t demo rootfs\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "example: sudo %s image build -t demo -f Dockerfile .\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "example: sudo %s container create --name demo -t demo --cow /bin/hello\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "example: sudo %s container exec demo /bin/echo hello\n", os.Args[0])
	os.Exit(1)
}

func imageCommand() error {
	if len(os.Args) < 3 {
		usage()
	}

	switch os.Args[2] {
	case "build":
		return imageBuild()
	case "ls":
		return imageList()
	case "rm":
		return imageRemove()
	case "export":
		return imageExport()
	case "import":
		return imageImport()
	case "inspect":
		return imageInspect()
	default:
		usage()
	}
	return nil
}

func containerCommand() error {
	if len(os.Args) < 3 {
		usage()
	}

	switch os.Args[2] {
	case "create":
		return containerCreate()
	case "ls":
		return containerList()
	case "inspect":
		return containerInspect()
	case "start":
		return containerStart()
	case "stop":
		return containerStop()
	case "rm":
		return containerRemove()
	case "exec":
		return containerExec()
	default:
		usage()
	}
	return nil
}
