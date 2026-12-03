//go:build linux

package runner

import (
	"encoding/gob"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// outputGrace is how long the runner keeps reading a command's output after the command itself
// has exited: a background child that still holds the output open must not hold the reply.
const outputGrace = time.Second

// Install puts this executable first on PATH under the name "bash", so that every "bash" this
// process starts is the relay. cleanup removes it again.
func Install() (cleanup func(), err error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "artex-relay-")
	if err != nil {
		return nil, err
	}
	if err := os.Symlink(exe, filepath.Join(dir, "bash")); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	Installed = true
	return func() { os.RemoveAll(dir) }, nil
}

// Relay is the whole life of the relay process: run args (its own command line, "bash" first)
// in the runner and return the exit code.
func Relay(args []string) int {
	dir, _ := os.Getwd()
	return relay(os.Getenv(AddrVar), args, dir, os.Environ(), os.Stdin, os.Stdout, os.Stderr)
}

// Exit codes of the relay itself, in the shell's range for "could not run the command".
const (
	exitNoRunner = 126
	exitLost     = 125
)

func relay(addr string, args []string, dir string, env []string, stdin *os.File, stdout, stderr io.Writer) int {
	if addr == "" {
		fmt.Fprintf(stderr, "【ARTEX】コマンドを実行できません: ランナーが設定されていません（%s）。この構成では、コマンドをサーバーと同じ場所では実行しません。\n", AddrVar)
		return exitNoRunner
	}
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		fmt.Fprintf(stderr, "【ARTEX】コマンドを実行できません: ランナーに接続できません（%v）。\n", err)
		return exitNoRunner
	}
	defer conn.Close()
	enc := gob.NewEncoder(conn)
	var mu sync.Mutex
	send := func(m msg) error {
		mu.Lock()
		defer mu.Unlock()
		return enc.Encode(m)
	}

	start := msg{Kind: kStart, Args: args, Dir: dir, Env: forwardEnv(env)}
	fd := int(stdin.Fd())
	if old, err := unix.IoctlGetTermios(fd, unix.TCGETS); err == nil {
		// A terminal: the runner opens one for the command, and this one only carries bytes.
		raw := *old
		raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
		raw.Oflag &^= unix.OPOST
		raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
		raw.Cflag = raw.Cflag&^(unix.CSIZE|unix.PARENB) | unix.CS8
		raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
		if err := unix.IoctlSetTermios(fd, unix.TCSETS, &raw); err == nil {
			defer unix.IoctlSetTermios(fd, unix.TCSETS, old)
		}
		start.TTY = true
		size := func() (rows, cols uint16) {
			if ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ); err == nil {
				return ws.Row, ws.Col
			}
			return 0, 0
		}
		start.Rows, start.Cols = size()
		winch := make(chan os.Signal, 1)
		signal.Notify(winch, unix.SIGWINCH)
		defer signal.Stop(winch)
		go func() {
			for range winch {
				rows, cols := size()
				send(msg{Kind: kResize, Rows: rows, Cols: cols})
			}
		}()
	}
	if err := send(start); err != nil {
		fmt.Fprintf(stderr, "【ARTEX】コマンドを実行できません: ランナーへ送れません（%v）。\n", err)
		return exitNoRunner
	}
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := stdin.Read(buf)
			if n > 0 && send(msg{Kind: kStdin, Data: buf[:n]}) != nil {
				return
			}
			if err != nil {
				send(msg{Kind: kStdinEOF})
				return
			}
		}
	}()
	dec := gob.NewDecoder(conn)
	for {
		var m msg
		if err := dec.Decode(&m); err != nil {
			fmt.Fprintf(stderr, "\n【ARTEX】ランナーとの接続が切れました（%v）。\n", err)
			return exitLost
		}
		switch m.Kind {
		case kStdout:
			stdout.Write(m.Data)
		case kStderr:
			stderr.Write(m.Data)
		case kExit:
			return m.Code
		}
	}
}

// Serve runs the commands that arrive on ln, one per connection, until ln is closed. dataDir is
// the data dir as the runner sees it: a command started in a run's folder there gets that run's
// own HOME (runHome); "" leaves every command the runner's HOME.
//
// There is no authentication: the listener belongs on the sandbox network, where only the
// server and the runner itself are, and a command inside the runner gains nothing by asking
// the runner to run a command.
func Serve(ln net.Listener, dataDir string) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go handle(conn, dataDir)
	}
}

func handle(conn net.Conn, dataDir string) {
	defer conn.Close()
	dec, enc := gob.NewDecoder(conn), gob.NewEncoder(conn)
	var mu sync.Mutex
	send := func(m msg) error {
		mu.Lock()
		defer mu.Unlock()
		return enc.Encode(m)
	}
	out := func(kind byte) io.Writer {
		return writerFunc(func(p []byte) (int, error) { return len(p), send(msg{Kind: kind, Data: p}) })
	}
	var h msg
	if err := dec.Decode(&h); err != nil || h.Kind != kStart || len(h.Args) == 0 {
		return
	}
	// A run's command never falls back to the HOME every run shares: a command can make this fail
	// (a link in the HOME's place), and the fallback would be the very thing the link was after.
	home, err := runHome(dataDir, h.Dir)
	if err != nil {
		send(msg{Kind: kStderr, Data: []byte("【ARTEX】コマンドを実行できません: この実行の HOME（作業用フォルダーの " + HomeDirName + "）を用意できません（" + err.Error() + "）。ほかの実行と共有する HOME では実行しません。\n")})
		send(msg{Kind: kExit, Code: exitNoRunner})
		return
	}
	cmd := exec.Command(h.Args[0], h.Args[1:]...)
	cmd.Dir = h.Dir
	cmd.Env = commandEnv(os.Environ(), h.Env, home)

	var (
		stdin io.WriteCloser
		ptmx  *os.File
		wait  = cmd.Wait
	)
	if h.TTY {
		// StartWithSize makes the command a session leader, so its pid is also its group.
		ptmx, err = pty.StartWithSize(cmd, &pty.Winsize{Rows: h.Rows, Cols: h.Cols})
		if err == nil {
			defer ptmx.Close()
			stdin = ptmx
			copied := make(chan struct{})
			go func() { io.Copy(out(kStdout), ptmx); close(copied) }()
			wait = func() error {
				err := cmd.Wait()
				select {
				case <-copied:
				case <-time.After(outputGrace):
				}
				return err
			}
		}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Stdout, cmd.Stderr = out(kStdout), out(kStderr)
		cmd.WaitDelay = outputGrace
		if stdin, err = cmd.StdinPipe(); err == nil {
			err = cmd.Start()
		}
	}
	if err != nil {
		send(msg{Kind: kStderr, Data: []byte("【ARTEX】ランナーでコマンドを起動できません: " + err.Error() + "\n")})
		send(msg{Kind: kExit, Code: exitNoRunner})
		return
	}

	exited := make(chan struct{})
	go func() {
		for {
			var m msg
			if err := dec.Decode(&m); err != nil {
				select {
				case <-exited:
				default:
					// The server side is gone while the command still runs: stop its whole group.
					syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				}
				return
			}
			switch m.Kind {
			case kStdin:
				stdin.Write(m.Data)
			case kStdinEOF:
				if !h.TTY { // a terminal has no end of input; closing it would hang up the command
					stdin.Close()
				}
			case kResize:
				if ptmx != nil {
					pty.Setsize(ptmx, &pty.Winsize{Rows: m.Rows, Cols: m.Cols})
				}
			}
		}
	}()

	wait()
	close(exited)
	code := exitNoRunner
	if ps := cmd.ProcessState; ps != nil {
		code = ps.ExitCode()
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = 128 + int(ws.Signal())
		}
	}
	send(msg{Kind: kExit, Code: code})
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Forward listens on ln and passes each connection on to upstream. The runner uses it to give
// commands the recording proxy on the loopback address they are told to use; the proxy still
// sees the connection coming from the sandbox network.
func Forward(ln net.Listener, upstream string) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			up, err := net.DialTimeout("tcp", upstream, 5*time.Second)
			if err != nil {
				log.Printf("[runner] 記録プロキシ %s に接続できません: %v", upstream, err)
				return
			}
			defer up.Close()
			go func() { io.Copy(up, conn); up.(*net.TCPConn).CloseWrite() }()
			io.Copy(conn, up)
		}()
	}
}
