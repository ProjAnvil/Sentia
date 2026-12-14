package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"sentia/internal/daemonctl"
	"sentia/internal/demo"
)

const (
	bankMarker = ".sentia-banking-demo"
	bankDir    = ".sentia_bank"
	bankStamp  = "sentia:banking-demo:v1\n"
)

// Never derive a deletion target from --data, SENTIA_HOME or the working directory.
func resetBankHome(tmp string) (*os.File, error) {
	if !filepath.IsAbs(tmp) {
		return nil, fmt.Errorf("expected an absolute system temporary directory, got %q", tmp)
	}
	dir := filepath.Join(tmp, bankDir)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || !privateDemoDir(info) {
		return nil, fmt.Errorf("refusing to reset unsafe demo directory %s", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	flags := os.O_RDWR
	if len(entries) == 0 {
		flags |= os.O_CREATE | os.O_EXCL
	} else if marker, err := root.Lstat(bankMarker); err != nil || !marker.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing to reset unmarked directory %s", dir)
	}
	lock, err := root.OpenFile(bankMarker, flags, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockDemoFile(lock, true); err != nil {
		lock.Close()
		return nil, fmt.Errorf("bank demo in use at %s: %w", dir, err)
	}
	if len(entries) == 0 {
		if _, err := lock.WriteString(bankStamp); err != nil {
			lock.Close()
			return nil, err
		}
		return lock, nil
	}
	stamp, err := io.ReadAll(io.LimitReader(lock, int64(len(bankStamp)+1)))
	if err != nil || string(stamp) != bankStamp {
		lock.Close()
		return nil, fmt.Errorf("refusing to reset directory with invalid demo marker: %s", dir)
	}
	entries, err = fs.ReadDir(root.FS(), ".")
	if err != nil {
		lock.Close()
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name() != bankMarker {
			if err := root.RemoveAll(entry.Name()); err != nil {
				lock.Close()
				return nil, err
			}
		}
	}
	return lock, nil
}

// Also protect a marked demo resumed with a standalone serve or agent command.
func holdBankHome(dir string) (func(), error) {
	f, err := os.Open(filepath.Join(dir, bankMarker))
	if errors.Is(err, os.ErrNotExist) {
		return func() {}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := lockDemoFile(f, false); err != nil {
		f.Close()
		return nil, fmt.Errorf("bank demo reset in progress: %w", err)
	}
	return func() { f.Close() }, nil
}

func runBankDemo(parent context.Context, dir, lang, addr string, reset, serve bool) error {
	if _, err := demo.ParseLang(lang); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if serve {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return err
		}
		if host == "" || host == "::" || host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		addr = net.JoinHostPort(host, port)
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("demo address unavailable before seeding: %w", err)
		}
		addr = listener.Addr().String()
		if err := listener.Close(); err != nil {
			return err
		}
	}
	var lock *os.File
	if reset {
		tmp := os.TempDir()
		lock, err = resetBankHome(tmp)
		if err != nil {
			return err
		}
		dir = filepath.Join(tmp, bankDir)
	} else if dir, err = filepath.Abs(dir); err != nil {
		return err
	} else if _, err := os.Stat(filepath.Join(dir, "sentia.db")); err == nil {
		return fmt.Errorf("demo requires a new data directory; %s already contains a database", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fmt.Printf("Banking demo (%s): SENTIA_HOME=%s\n", runtime.GOOS, dir)
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	child := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Env = append(os.Environ(), "SENTIA_HOME="+dir, "SENTIA_DATA="+dir,
			"REMBED_CACHE="+filepath.Join(dir, "cache", "rembed"))
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd
	}
	err = child("demo", "--lang", lang).Run()
	if lock != nil {
		lock.Close()
	}
	if err != nil {
		return fmt.Errorf("seed banking demo: %w", err)
	}
	if !serve {
		return nil
	}
	if reset {
		release, err := holdBankHome(dir)
		if err != nil {
			return err
		}
		defer release()
	}
	web := child("serve", "--addr", addr)
	if err := web.Start(); err != nil {
		return err
	}
	done := make(chan error, 2)
	go func() { done <- web.Wait() }()
	ready, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err := daemonctl.WaitReady(ready, web.Process.Pid, addr); err != nil {
		stop()
		<-done
		return fmt.Errorf("demo server did not become ready: %w", err)
	}
	fmt.Println("Banking demo:", webURL(addr))
	go func() { done <- child("agent").Run() }()
	err = <-done
	interrupted := ctx.Err() != nil
	stop()
	<-done
	if interrupted {
		return nil
	}
	if err == nil {
		return errors.New("demo server or agent stopped unexpectedly")
	}
	return fmt.Errorf("demo server or agent stopped: %w", err)
}
