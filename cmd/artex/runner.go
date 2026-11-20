package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"path/filepath"

	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/runner"
)

// sandboxCIDRVar names the network the runner container is on. Connections from it are held to
// stricter rules (server.SandboxGuard, traffic.SetSandboxNet).
const sandboxCIDRVar = "ARTEX_SANDBOX_CIDR"

// socksAddrVar is where the server's SOCKS5 gate listens (RFC 0004, 3b): TCP other than HTTP
// and HTTPS, for the runner's commands.
const socksAddrVar = "ARTEX_SOCKS_ADDR"

// sandboxConfig reads the runner setup, and refuses a setup that would leave the runner's
// traffic unjudged: a runner without its network named, a network that cannot be read, or no
// recording proxy to judge anything.
func sandboxConfig(runnerAddr, cidr, proxy string) (*net.IPNet, error) {
	if cidr == "" {
		if runnerAddr != "" {
			return nil, fmt.Errorf(locale.T("ランナー（%s）を使うには、ランナーのネットワークの範囲（%s）も必要です"), runner.AddrVar, sandboxCIDRVar)
		}
		return nil, nil
	}
	_, sandbox, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil, fmt.Errorf(locale.T("%s を読めません: %w"), sandboxCIDRVar, err)
	}
	if proxy == "" {
		return nil, errors.New(locale.T("ランナーを使う構成では、記録プロキシ（-proxy）を無効にできません"))
	}
	return sandbox, nil
}

// fileScopeRoots names where the file tools may read and write once commands run in the runner
// (RFC 0004, 3c): the work folders the runner also sees, and, to read only, the skills, the
// archives of noa and the files attached while drafting a task (their paths go into the task's
// description). Everything else in the server's container stays out of reach.
func fileScopeRoots(dataDir, skillDir string) (readWrite, readOnly []string) {
	return []string{filepath.Join(dataDir, "tasks"), filepath.Join(dataDir, "sessions")},
		[]string{skillDir, filepath.Join(dataDir, "noa"), filepath.Join(dataDir, "drafts")}
}

// runRunner is "artex runner": the process of the runner container. It runs the commands the
// server's relay sends, and offers them the server's recording proxy on its own loopback
// address — the address the server hands out in HTTP_PROXY.
func runRunner(args []string) int {
	fs := flag.NewFlagSet("runner", flag.ContinueOnError)
	listen := fs.String("listen", ":8790", "address the server's relay connects to")
	proxy := fs.String("proxy", "", "the server's recording proxy (host:port); offered to commands on the same port of 127.0.0.1")
	socks := fs.String("socks", "", "the server's SOCKS5 gate (host:port); offered to commands on the same port of 127.0.0.1")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	for _, upstream := range []string{*proxy, *socks} {
		if upstream == "" {
			continue
		}
		_, port, err := net.SplitHostPort(upstream)
		if err != nil {
			log.Printf("[runner] %v", err)
			return 2
		}
		pl, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
		if err != nil {
			log.Printf("[runner] %v", err)
			return 1
		}
		go runner.Forward(pl, upstream)
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Printf("[runner] %v", err)
		return 1
	}
	log.Printf(locale.T("[runner] コマンドを待ち受けます: %s（記録プロキシ: %s、SOCKS5: %s）"), *listen, *proxy, *socks)
	log.Printf("[runner] %v", runner.Serve(ln))
	return 1
}
