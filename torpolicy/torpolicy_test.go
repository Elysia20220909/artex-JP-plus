package torpolicy

import "testing"

func TestProxyIsTor(t *testing.T) {
	for raw, want := range map[string]bool{
		"":                                     false, // 直結
		"http://127.0.0.1:8080":                false,
		"socks5://10.0.0.1:1080":               false, // 普通の SOCKS5 は通す
		"http://127.0.0.1:9050":                false, // HTTP の 9050 は Tor の SOCKS ではない
		"socks5://127.0.0.1:9050":              true,
		"socks5://user:pw@tor-host:9150":       true,
		"SOCKS5://127.0.0.1:9050":              true,
		"socks5://abcdefghijklmnop.onion:1080": true,
		"http://proxy.example.onion:3128":      true,
		"not a url":                            false,
	} {
		if got := ProxyIsTor(raw); got != want {
			t.Errorf("ProxyIsTor(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestHostIsOnion(t *testing.T) {
	for raw, want := range map[string]bool{
		"":                              false,
		"example.com":                   false,
		"onion.example.com":             false,
		"myonion.com":                   false,
		"abc.onion":                     true,
		"ABC.Onion.":                    true,
		"abc.onion:8080":                true,
		"http://abc.onion/path?q=1":     true,
		"https://user@abc.onion:443/":   true,
		"https://example.com/abc.onion": false, // パス中の文字列は宛先ではない
	} {
		if got := HostIsOnion(raw); got != want {
			t.Errorf("HostIsOnion(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestCommandUsesTor(t *testing.T) {
	blocked := map[string]string{
		"tor":                                                 "tor-binary",
		"tor --SocksPort 9999 &":                              "tor-binary",
		"sudo tor -f /etc/tor/torrc":                          "tor-binary",
		"/usr/bin/tor":                                        "tor-binary",
		"cd /tmp && torsocks curl https://a.com":              "tor-binary",
		"echo hi; torify nmap -sT a.com":                      "tor-binary",
		"env FOO=1 torsocks wget https://a.com":               "tor-binary",
		"x=$(tor-resolve a.com)":                              "tor-binary",
		"curl -x socks5h://127.0.0.1:9050 https://a.com":      "tor-socks-proxy",
		"curl --socks5-hostname 127.0.0.1:9150 https://a.com": "tor-socks-proxy",
		"curl --socks5=localhost:9050 https://a.com":          "tor-socks-proxy",
		"ALL_PROXY=socks5://127.0.0.1:9050 nuclei -u a.com":   "tor-socks-proxy",
		"curl http://abcdefghijklmnop.onion/":                 "onion-url",
		"wget 'https://user@xyz.onion:8443/x'":                "onion-url",
	}
	for cmd, kind := range blocked {
		got, gotKind := CommandUsesTor(cmd)
		if !got || gotKind != kind {
			t.Errorf("CommandUsesTor(%q) = (%v, %q), want (true, %q)", cmd, got, gotKind, kind)
		}
	}
	for _, cmd := range []string{
		"",
		"ls -la",
		"curl https://acme.com/",
		"curl -x socks5://10.0.0.1:1080 https://acme.com/", // 普通の SOCKS5
		"curl -x http://127.0.0.1:8788 https://acme.com/",
		"curl http://acme.com:9050/",      // 対象のポートがたまたま 9050
		"nmap -p 9050,9150 acme.com",      // Tor ポートの有無を調べる診断は正当
		"grep -rn '\\.onion' access.log",  // 検知調査の検索語
		"cat tor",                         // 引数としての tor
		"ls /etc/tor",                     // 設定ディレクトリを見るだけ
		"apt list --installed | grep tor", // 引数としての tor
		"./monitor --mode storage",        // 部分一致しない
		"vectorize input.txt",
		"curl https://acme.com/abc.onion", // パス中の文字列
		"curl -x socks5://10.0.0.1:19050 https://acme.com/",
	} {
		if got, kind := CommandUsesTor(cmd); got {
			t.Errorf("CommandUsesTor(%q) blocked as %q, want allow", cmd, kind)
		}
	}
}

func TestInputTargetsOnion(t *testing.T) {
	if !InputTargetsOnion([]byte(`{"url":"http://abcdefghijklmnop.onion/login"}`)) {
		t.Error("an .onion URL in tool input must be detected")
	}
	for _, in := range []string{
		``,
		`{"url":"https://acme.com/"}`,
		`{"note":"the page links to a hidden service (abc.onion) — report it"}`, // 所見の記録は妨げない
	} {
		if InputTargetsOnion([]byte(in)) {
			t.Errorf("InputTargetsOnion(%q) = true, want false", in)
		}
	}
}
