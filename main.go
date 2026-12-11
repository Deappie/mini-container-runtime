package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("mini: ")

	if len(os.Args) < 4 {
		log.Fatal("usage: mini run <rootfs> <command> [args...]")
	}

	switch os.Args[1] {
	case "run":
		os.Exit(run(os.Args[2], os.Args[3:]))
	case "child":
		child(os.Args[2], os.Args[3:])
	default:
		log.Fatalf("unknown command %q", os.Args[1])
	}
}

func run(image string, args []string) int {
	id := strconv.Itoa(os.Getpid())

	rootfs, cleanupFS, err := mountOverlay(id, image)
	if err != nil {
		log.Printf("filesystem: %v", err)
		return 1
	}
	defer cleanupFS()

	cgroup, cleanupCgroup, err := createCgroup(id, defaultLimits)
	if err != nil {
		log.Printf("cgroup: %v", err)
		return 1
	}
	defer cleanupCgroup()

	// rerun this same binary as "child" inside the new namespaces
	cmd := exec.Command("/proc/self/exe", append([]string{"child", rootfs}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | // hostname
			syscall.CLONE_NEWPID | // process IDs
			syscall.CLONE_NEWNS | // mounts
			syscall.CLONE_NEWIPC | // shared memory, semaphores
			syscall.CLONE_NEWNET, // network interfaces
		UseCgroupFD: true, // start the child directly inside the cgroup
		CgroupFD:    int(cgroup.Fd()),
	}

	err = cmd.Run()

	if events, _ := os.ReadFile(filepath.Join(cgroup.Name(), "memory.events")); oomKilled(events) {
		log.Printf("container was killed: out of memory")
	}

	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exitErr):
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal())
		}
		return exitErr.ExitCode()
	default:
		log.Printf("run: %v", err)
		return 1
	}
}

func child(rootfs string, args []string) {
	must(syscall.Sethostname([]byte("mini")))

	must(syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""))

	must(pivotRoot(rootfs))
	must(syscall.Mount("proc", "/proc", "proc", 0, ""))
	must(setupDev())

	env := []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root"}
	path, err := exec.LookPath(args[0])
	if err != nil {
		log.Fatalf("%s: command not found", args[0])
	}

	// replace this process with the user's command, which becomes PID 1
	must(syscall.Exec(path, args, env))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
