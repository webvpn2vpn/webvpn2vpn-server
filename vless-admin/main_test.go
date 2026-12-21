// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSaveStatePreservesUnrelatedConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sing-box.json")
	initial := `{
  "log": {"level": "info"},
  "inbounds": [{
    "type": "vless",
    "tag": "vless-ws-in",
    "listen": "0.0.0.0",
    "listen_port": 12333,
    "users": [{"name": "old", "uuid": "11111111-1111-4111-8111-111111111111"}],
    "transport": {"type": "ws", "path": "/tunnel"}
  }],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	oldCfg, oldSvc := *cfgPath, *svcPath
	*cfgPath = path
	defer func() { *cfgPath, *svcPath = oldCfg, oldSvc }()

	st, err := loadState()
	if err != nil {
		t.Fatal(err)
	}
	st.Port = 23456
	st.Path = "/ws"
	st.Users = []User{{Name: "alice", UUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}}
	adminPt = 8088
	if err := validate(st); err != nil {
		t.Fatalf("validate returned error: %v", err)
	}
	if err := saveState(st); err != nil {
		t.Fatalf("saveState returned error: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	inb := root["inbounds"].([]any)[0].(map[string]any)
	if inb["tag"] != "vless-ws-in" || inb["listen"] != "0.0.0.0" || inb["listen_port"].(float64) != 23456 {
		t.Fatalf("inbound fields not preserved as expected: %#v", inb)
	}
	tr := inb["transport"].(map[string]any)
	if tr["type"] != "ws" || tr["path"] != "/ws" {
		t.Fatalf("transport unexpected: %#v", tr)
	}
	outb := root["outbounds"].([]any)[0].(map[string]any)
	if outb["type"] != "direct" || outb["tag"] != "direct" {
		t.Fatalf("outbound changed: %#v", outb)
	}
	if rawLog := root["log"].(map[string]any); rawLog["level"] != "info" {
		t.Fatalf("unrelated log config changed: %#v", rawLog)
	}
}

func TestValidateRejectsUnsafeValues(t *testing.T) {
	adminPt = 8088
	valid := func() *State {
		return &State{
			Port:  12333,
			Path:  "/tunnel",
			Users: []User{{Name: "home", UUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}},
		}
	}
	cases := []struct {
		name string
		edit func(*State)
	}{
		{"privileged port", func(s *State) { s.Port = 80 }},
		{"port conflict", func(s *State) { s.Port = 8088 }},
		{"missing slash", func(s *State) { s.Path = "tunnel" }},
		{"parent traversal", func(s *State) { s.Path = "/../x" }},
		{"no users", func(s *State) { s.Users = nil }},
		{"invalid uuid", func(s *State) { s.Users[0].UUID = "not-a-uuid" }},
		{"duplicate uuid", func(s *State) {
			s.Users = append(s.Users, User{Name: "other", UUID: s.Users[0].UUID})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := valid()
			tc.edit(st)
			if err := validate(st); err == nil {
				t.Fatalf("expected validation error for %#v", st)
			}
		})
	}
	if err := validate(valid()); err != nil {
		t.Fatalf("valid state rejected: %v", err)
	}
}

func TestBasicAuth(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	h := basicAuth(Creds{User: "admin", Password: "secret"}, next)

	for _, tc := range []struct {
		name, user, pass string
		want             int
	}{
		{"valid", "admin", "secret", http.StatusOK},
		{"bad password", "admin", "wrong", http.StatusUnauthorized},
		{"bad user", "root", "secret", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.SetBasicAuth(tc.user, tc.pass)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if tc.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") == "" {
				t.Fatal("missing WWW-Authenticate challenge")
			}
		})
	}
}

func TestRequirePostAndCustomHeader(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requirePost(w, r) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	for _, tc := range []struct {
		name   string
		method string
		header string
		want   int
	}{
		{"post with header", http.MethodPost, "vless-admin", http.StatusNoContent},
		{"get", http.MethodGet, "vless-admin", http.StatusMethodNotAllowed},
		{"missing header", http.MethodPost, "", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/config", nil)
			if tc.header != "" {
				req.Header.Set("X-Requested-With", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestStatusIncludesConfiguredDisplayValues(t *testing.T) {
	oldHost, oldIP := *vpnHost, *targetIP
	*vpnHost, *targetIP = "webvpn.example.edu.cn", "10.0.0.10"
	defer func() { *vpnHost, *targetIP = oldHost, oldIP }()

	got := currentStatus(&State{Port: 12333, Path: "/tunnel"})
	if got.TargetIP != "10.0.0.10" || got.WebVPNHost != "webvpn.example.edu.cn" {
		t.Fatalf("display fields missing: %#v", got)
	}
}

func TestPageHasGenericDisplayFields(t *testing.T) {
	for _, fragment := range []string{`id="c-vpnhost"`, `id="c-ip"`, "客户端填写参数"} {
		if !strings.Contains(pageHTML, fragment) {
			t.Fatalf("pageHTML missing %q", fragment)
		}
	}
}

var deviceQueryOrder = []string{"v", "name", "portal", "host", "port", "path", "uuid"}

type deviceLink struct {
	raw   string
	query string
	order []string
	vals  map[string]string
}

func isUnreserved(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
		c == '-' || c == '.' || c == '_' || c == '~'
}

// parseDeviceLink validates the strict SR-01@r2 single-device link encoding and
// returns the decoded query values.
func parseDeviceLink(t *testing.T, link string) deviceLink {
	t.Helper()
	const prefix = "webvpn2vpn://device?"
	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("link missing %q prefix: %q", prefix, link)
	}
	query := strings.TrimPrefix(link, prefix)
	out := deviceLink{raw: link, query: query, vals: map[string]string{}}
	for _, part := range strings.Split(query, "&") {
		k, v, ok := strings.Cut(part, "=")
		if !ok || k == "" {
			t.Fatalf("malformed query segment %q in %q", part, link)
		}
		if _, dup := out.vals[k]; dup {
			t.Fatalf("duplicate query key %q in %q", k, link)
		}
		if strings.ContainsAny(v, "+= ") {
			t.Fatalf("query value for %q contains non-canonical character: %q", k, v)
		}
		for i := 0; i < len(v); i++ {
			c := v[i]
			if isUnreserved(c) {
				continue
			}
			if c != '%' || i+2 >= len(v) || !isUpperHex(v[i+1]) || !isUpperHex(v[i+2]) {
				t.Fatalf("query value for %q has non-canonical encoding: %q", k, v)
			}
			i += 2
		}
		dec, err := url.QueryUnescape(v)
		if err != nil {
			t.Fatalf("decode %q value %q: %v", k, v, err)
		}
		out.order = append(out.order, k)
		out.vals[k] = dec
	}
	if len(out.order) != len(deviceQueryOrder) {
		t.Fatalf("query order = %v, want %v", out.order, deviceQueryOrder)
	}
	for i, k := range deviceQueryOrder {
		if out.order[i] != k {
			t.Fatalf("query order = %v, want %v", out.order, deviceQueryOrder)
		}
	}
	if _, ok := out.vals["mode"]; ok {
		t.Fatalf("link must not contain mode: %q", link)
	}
	if _, ok := out.vals["cidrs"]; ok {
		t.Fatalf("link must not contain cidrs: %q", link)
	}
	if u, err := url.Parse(link); err != nil || u.Scheme != "webvpn2vpn" || u.Host != "device" {
		t.Fatalf("url.Parse(%q) = %v, %v", link, u, err)
	}
	return out
}

func isUpperHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')
}

func TestBuildImportLinkCanonicalVector(t *testing.T) {
	got := buildImportLink("盒子", "webvpn.hnust.edu.cn", "10.0.0.1", 12333, "/tunnel", "11111111-1111-4111-8111-111111111111")
	const want = "webvpn2vpn://device?v=1&name=%E7%9B%92%E5%AD%90&portal=webvpn.hnust.edu.cn&host=10.0.0.1&port=12333&path=%2Ftunnel&uuid=11111111-1111-4111-8111-111111111111"
	if got != want {
		t.Fatalf("import link mismatch:\n got  %s\n want %s", got, want)
	}
	dl := parseDeviceLink(t, got)
	wantVals := map[string]string{
		"v":      "1",
		"name":   "盒子",
		"portal": "webvpn.hnust.edu.cn",
		"host":   "10.0.0.1",
		"port":   "12333",
		"path":   "/tunnel",
		"uuid":   "11111111-1111-4111-8111-111111111111",
	}
	for _, k := range deviceQueryOrder {
		if dl.vals[k] != wantVals[k] {
			t.Fatalf("query %s = %q, want %q", k, dl.vals[k], wantVals[k])
		}
	}
}

func TestBuildImportLinkPercentEncodingRoundTrip(t *testing.T) {
	name := "盒子 实验室"
	portal := "webvpn.example.edu.cn"
	host := "10.0.0.10"
	path := "/tunnel/中文 路径"
	uuid := "11111111-1111-4111-8111-111111111111"
	got := buildImportLink(name, portal, host, 23456, path, uuid)
	dl := parseDeviceLink(t, got)
	if dl.vals["name"] != name || dl.vals["host"] != host || dl.vals["path"] != path ||
		dl.vals["uuid"] != uuid || dl.vals["port"] != "23456" {
		t.Fatalf("round trip mismatch: %#v", dl.vals)
	}
	if !strings.Contains(got, "name=%E7%9B%92%E5%AD%90%20%E5%AE%9E%E9%AA%8C%E5%AE%A4&") {
		t.Fatalf("space must encode as %%20 with uppercase hex: %s", got)
	}
	if strings.Contains(got, "+") {
		t.Fatalf("link must not use '+' for space: %s", got)
	}
	// Unreserved characters stay literal; reserved ones are percent-encoded.
	enc := encodeImportValue("Az09-._~ /?&=+%")
	const wantEnc = "Az09-._~%20%2F%3F%26%3D%2B%25"
	if enc != wantEnc {
		t.Fatalf("encodeImportValue = %q, want %q", enc, wantEnc)
	}
	if dec, err := url.QueryUnescape(enc); err != nil || dec != "Az09-._~ /?&=+%" {
		t.Fatalf("QueryUnescape(%q) = %q, %v", enc, dec, err)
	}
}

func TestCurrentStatusImportsPerUser(t *testing.T) {
	oldHost, oldIP := *vpnHost, *targetIP
	*vpnHost, *targetIP = "webvpn.example.edu.cn", "10.0.0.10"
	defer func() { *vpnHost, *targetIP = oldHost, oldIP }()

	users := []User{
		{Name: "alice", UUID: "11111111-1111-4111-8111-111111111111"},
		{Name: "盒子", UUID: "11111111-1111-4111-8111-111111111111"},
	}
	st := &State{Port: 12333, Path: "/tunnel", Users: users}
	s := currentStatus(st)
	if len(s.Imports) != len(users) {
		t.Fatalf("imports len = %d, want %d", len(s.Imports), len(users))
	}
	for i, u := range users {
		imp := s.Imports[i]
		if imp.Name != u.Name || imp.UUID != u.UUID {
			t.Fatalf("imports[%d] user mismatch: %#v want %#v", i, imp, u)
		}
		want := buildImportLink(u.Name, "webvpn.example.edu.cn", "10.0.0.10", 12333, "/tunnel", u.UUID)
		if imp.Link != want {
			t.Fatalf("imports[%d].link = %q, want %q", i, imp.Link, want)
		}
		dl := parseDeviceLink(t, imp.Link)
		if dl.vals["v"] != "1" || dl.vals["name"] != u.Name || dl.vals["portal"] != "webvpn.example.edu.cn" ||
			dl.vals["host"] != "10.0.0.10" || dl.vals["port"] != "12333" || dl.vals["path"] != "/tunnel" ||
			dl.vals["uuid"] != u.UUID {
			t.Fatalf("imports[%d] decoded fields unexpected: %#v", i, dl.vals)
		}
	}
}

func TestImportsEmptyWhenParametersMissing(t *testing.T) {
	oldHost, oldIP := *vpnHost, *targetIP
	defer func() { *vpnHost, *targetIP = oldHost, oldIP }()

	st := &State{
		Port:  12333,
		Path:  "/tunnel",
		Users: []User{{Name: "alice", UUID: "11111111-1111-4111-8111-111111111111"}},
	}

	*vpnHost, *targetIP = "", "10.0.0.10"
	s := currentStatus(st)
	if len(s.Imports) != 0 {
		t.Fatalf("expected empty imports without webvpn host, got %#v", s.Imports)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"imports":[]`) {
		t.Fatalf("empty imports must marshal as [], got %s", b)
	}

	*vpnHost, *targetIP = "webvpn.example.edu.cn", ""
	if got := buildImports(st, nil); len(got) != 0 {
		t.Fatalf("expected empty imports without target ip or addresses, got %#v", got)
	}
	onlyLoopback := []Addr{{Iface: "lo", IP: "127.0.0.1"}, {Iface: "eth0", IP: "fe80::1"}}
	if got := buildImports(st, onlyLoopback); len(got) != 0 {
		t.Fatalf("expected empty imports with no usable IPv4 address, got %#v", got)
	}
	emptyStatus := Status{OK: true, Imports: buildImports(st, nil)}
	b, err = json.Marshal(emptyStatus)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"imports":[]`) {
		t.Fatalf("empty imports from buildImports must marshal as [], got %s", b)
	}
}

func TestImportHostSelection(t *testing.T) {
	oldHost, oldIP := *vpnHost, *targetIP
	*vpnHost, *targetIP = "webvpn.example.edu.cn", ""
	defer func() { *vpnHost, *targetIP = oldHost, oldIP }()

	st := &State{
		Port:  23456,
		Path:  "/ws",
		Users: []User{{Name: "alice", UUID: "11111111-1111-4111-8111-111111111111"}},
	}
	addrs := []Addr{
		{Iface: "lo", IP: "127.0.0.1"},
		{Iface: "eth0", IP: "10.0.0.10"},
		{Iface: "eth1", IP: "192.168.1.5"},
	}
	imps := buildImports(st, addrs)
	if len(imps) != 1 {
		t.Fatalf("imports len = %d, want 1", len(imps))
	}
	dl := parseDeviceLink(t, imps[0].Link)
	if dl.vals["host"] != "10.0.0.10" || dl.vals["port"] != "23456" || dl.vals["path"] != "/ws" {
		t.Fatalf("fallback host selection unexpected: %#v", dl.vals)
	}

	*targetIP = "10.9.9.9"
	imps = buildImports(st, addrs)
	if len(imps) != 1 {
		t.Fatalf("imports len = %d, want 1", len(imps))
	}
	dl = parseDeviceLink(t, imps[0].Link)
	if dl.vals["host"] != "10.9.9.9" {
		t.Fatalf("explicit target-ip should take precedence, got host %q", dl.vals["host"])
	}
}

func TestPageHasImportCard(t *testing.T) {
	for _, fragment := range []string{
		"导入到 App",
		`id="imports"`,
		"复制链接",
		"data-copy",
		"未配置 WebVPN 域名或内网主机地址",
		"renderImports",
	} {
		if !strings.Contains(pageHTML, fragment) {
			t.Fatalf("pageHTML missing %q", fragment)
		}
	}
	for _, external := range []string{"http://", "https://", "<script src", "<link "} {
		if strings.Contains(pageHTML, external) {
			t.Fatalf("pageHTML must not reference external resources, found %q", external)
		}
	}
}

var groupDevices = []ImportDevice{
	{
		Name:   "盒子",
		Portal: "webvpn.hnust.edu.cn",
		Host:   "10.0.0.1",
		Port:   12333,
		Path:   "/tunnel",
		UUID:   "11111111-1111-4111-8111-111111111111",
	},
	{
		Name:   "实验室",
		Portal: "webvpn.hnust.edu.cn",
		Host:   "192.168.42.1",
		Port:   12345,
		Path:   "/lab",
		UUID:   "22222222-2222-4222-8222-222222222222",
	},
}

func TestBuildGroupLinkCanonicalVector(t *testing.T) {
	const want = "webvpn2vpn://group?v=1&name=%E7%9B%92%E5%AD%90%E5%88%86%E7%BB%84&devices=W3sibmFtZSI6IuebkuWtkCIsInBvcnRhbCI6IndlYnZwbi5obnVzdC5lZHUuY24iLCJob3N0IjoiMTAuMC4wLjEiLCJwb3J0IjoxMjMzMywicGF0aCI6Ii90dW5uZWwiLCJ1dWlkIjoiMTExMTExMTEtMTExMS00MTExLTgxMTEtMTExMTExMTExMTExIn0seyJuYW1lIjoi5a6e6aqM5a6kIiwicG9ydGFsIjoid2VidnBuLmhudXN0LmVkdS5jbiIsImhvc3QiOiIxOTIuMTY4LjQyLjEiLCJwb3J0IjoxMjM0NSwicGF0aCI6Ii9sYWIiLCJ1dWlkIjoiMjIyMjIyMjItMjIyMi00MjIyLTgyMjItMjIyMjIyMjIyMjIyIn1d"
	got := buildGroupLink("盒子分组", groupDevices)
	if got != want {
		t.Fatalf("group link mismatch:\n got  %s\n want %s", got, want)
	}
	const prefix = "webvpn2vpn://group?v=1&name=%E7%9B%92%E5%AD%90%E5%88%86%E7%BB%84&devices="
	if !strings.HasPrefix(got, prefix) {
		t.Fatalf("group link prefix mismatch: %s", got)
	}
	enc := strings.TrimPrefix(got, prefix)
	if strings.ContainsAny(enc, "=+/") {
		t.Fatalf("devices must be unpadded base64url: %q", enc)
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		t.Fatalf("decode devices: %v", err)
	}
	const wantJSON = `[{"name":"盒子","portal":"webvpn.hnust.edu.cn","host":"10.0.0.1","port":12333,"path":"/tunnel","uuid":"11111111-1111-4111-8111-111111111111"},{"name":"实验室","portal":"webvpn.hnust.edu.cn","host":"192.168.42.1","port":12345,"path":"/lab","uuid":"22222222-2222-4222-8222-222222222222"}]`
	if string(raw) != wantJSON {
		t.Fatalf("devices JSON mismatch:\n got  %s\n want %s", raw, wantJSON)
	}
}

func TestBuildGroupLinkDefaultsAndEmpty(t *testing.T) {
	one := []ImportDevice{groupDevices[0]}
	const defaultPrefix = "webvpn2vpn://group?v=1&name=%E5%85%A8%E9%83%A8%E8%AE%BE%E5%A4%87&devices="
	for _, name := range []string{"", "   "} {
		got := buildGroupLink(name, one)
		if !strings.HasPrefix(got, defaultPrefix) {
			t.Fatalf("buildGroupLink(%q) = %q, want default name prefix %q", name, got, defaultPrefix)
		}
	}
	trimmed := buildGroupLink("  盒子 分组  ", one)
	if !strings.HasPrefix(trimmed, "webvpn2vpn://group?v=1&name=%E7%9B%92%E5%AD%90%20%E5%88%86%E7%BB%84&devices=") {
		t.Fatalf("trimmed/encoded group name mismatch: %q", trimmed)
	}
	if got := buildGroupLink("盒子分组", nil); got != "" {
		t.Fatalf("nil devices should return empty link, got %q", got)
	}
	if got := buildGroupLink("盒子分组", []ImportDevice{}); got != "" {
		t.Fatalf("empty devices should return empty link, got %q", got)
	}
}

func TestCurrentStatusGroupImport(t *testing.T) {
	oldHost, oldIP := *vpnHost, *targetIP
	*vpnHost, *targetIP = "webvpn.example.edu.cn", "10.0.0.10"
	defer func() { *vpnHost, *targetIP = oldHost, oldIP }()

	users := []User{
		{Name: "alice", UUID: "11111111-1111-4111-8111-111111111111"},
		{Name: "盒子", UUID: "11111111-1111-4111-8111-111111111111"},
	}
	st := &State{Port: 12333, Path: "/tunnel", Users: users}
	s := currentStatus(st)
	if s.GroupImport == nil {
		t.Fatal("group_import is nil, want value")
	}
	if s.GroupImport.Name != defaultGroupName || s.GroupImport.Count != 2 {
		t.Fatalf("group_import = %#v, want name=%q count=2", s.GroupImport, defaultGroupName)
	}
	wantDevices := []ImportDevice{
		{Name: "alice", Portal: "webvpn.example.edu.cn", Host: "10.0.0.10", Port: 12333, Path: "/tunnel", UUID: users[0].UUID},
		{Name: "盒子", Portal: "webvpn.example.edu.cn", Host: "10.0.0.10", Port: 12333, Path: "/tunnel", UUID: users[1].UUID},
	}
	if want := buildGroupLink(defaultGroupName, wantDevices); s.GroupImport.Link != want {
		t.Fatalf("group_import.link = %q, want %q", s.GroupImport.Link, want)
	}
	encoded := strings.SplitN(s.GroupImport.Link, "&devices=", 2)
	if len(encoded) != 2 {
		t.Fatalf("group link missing devices: %q", s.GroupImport.Link)
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded[1])
	if err != nil {
		t.Fatalf("decode devices: %v", err)
	}
	var decoded []ImportDevice
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal devices: %v", err)
	}
	if len(decoded) != 2 || decoded[0] != wantDevices[0] || decoded[1] != wantDevices[1] {
		t.Fatalf("decoded devices mismatch: %#v, want %#v", decoded, wantDevices)
	}

	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{`"imports":[`, `"group_import":{"name":"全部设备","link":"webvpn2vpn://group?v=1`, `"count":2`} {
		if !strings.Contains(string(b), frag) {
			t.Fatalf("status JSON missing %q: %s", frag, b)
		}
	}
	var decodedStatus map[string]interface{}
	if err := json.Unmarshal(b, &decodedStatus); err != nil {
		t.Fatalf("decode status JSON: %v", err)
	}
	giMap, ok := decodedStatus["group_import"].(map[string]interface{})
	if !ok {
		t.Fatalf("group_import missing from status JSON: %#v", decodedStatus["group_import"])
	}
	if giMap["name"] != defaultGroupName || giMap["link"] != s.GroupImport.Link || giMap["count"].(float64) != 2 {
		t.Fatalf("decoded group_import mismatch: %#v", giMap)
	}

	named := currentStatusWithGroupName(st, "  盒子分组 ")
	if named.GroupImport == nil || named.GroupImport.Name != "盒子分组" {
		t.Fatalf("named group_import = %#v", named.GroupImport)
	}
	if !strings.Contains(named.GroupImport.Link, "&name=%E7%9B%92%E5%AD%90%E5%88%86%E7%BB%84&devices=") {
		t.Fatalf("named group link unexpected: %q", named.GroupImport.Link)
	}
	fallback := currentStatusWithGroupName(st, "")
	if fallback.GroupImport == nil || fallback.GroupImport.Name != defaultGroupName {
		t.Fatalf("empty group name should fall back to default: %#v", fallback.GroupImport)
	}

	*vpnHost = ""
	noPortal := currentStatus(st)
	if noPortal.GroupImport != nil {
		t.Fatalf("missing portal should yield nil group_import, got %#v", noPortal.GroupImport)
	}
	b, err = json.Marshal(noPortal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"group_import":null`) {
		t.Fatalf("nil group_import must marshal as null: %s", b)
	}
	if got := buildGroupImport(st, "webvpn.example.edu.cn", "", ""); got != nil {
		t.Fatalf("missing host should yield nil group_import, got %#v", got)
	}
	if got := buildGroupImport(&State{Port: 12333, Path: "/tunnel"}, "webvpn.example.edu.cn", "10.0.0.10", ""); got != nil {
		t.Fatalf("no users should yield nil group_import, got %#v", got)
	}
}

func writeTestConfig(t *testing.T, users []User) string {
	t.Helper()
	rawUsers := make([]map[string]interface{}, 0, len(users))
	for _, u := range users {
		rawUsers = append(rawUsers, map[string]interface{}{"name": u.Name, "uuid": u.UUID})
	}
	root := map[string]interface{}{
		"inbounds": []interface{}{map[string]interface{}{
			"type":        "vless",
			"listen_port": 12333,
			"users":       rawUsers,
			"transport":   map[string]interface{}{"type": "ws", "path": "/tunnel"},
		}},
	}
	b, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sing-box.json")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStatusAPIGroupNameQuery(t *testing.T) {
	cfg := writeTestConfig(t, []User{
		{Name: "alice", UUID: "11111111-1111-4111-8111-111111111111"},
		{Name: "盒子", UUID: "11111111-1111-4111-8111-111111111111"},
	})
	oldCfg, oldHost, oldIP, oldAdmin := *cfgPath, *vpnHost, *targetIP, adminPt
	*cfgPath, *vpnHost, *targetIP, adminPt = cfg, "webvpn.example.edu.cn", "10.0.0.10", 8088
	defer func() {
		*cfgPath, *vpnHost, *targetIP, adminPt = oldCfg, oldHost, oldIP, oldAdmin
	}()

	call := func(target string) Status {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		handleStatus(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d body=%s", target, rec.Code, rec.Body.String())
		}
		var s Status
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			t.Fatalf("decode status: %v", err)
		}
		return s
	}

	s := call("/api/status")
	if s.GroupImport == nil || s.GroupImport.Name != defaultGroupName || s.GroupImport.Count != 2 {
		t.Fatalf("default status group_import unexpected: %#v", s.GroupImport)
	}
	if len(s.Imports) != 2 || s.Imports[0].Name != "alice" || s.Imports[1].UUID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("imports unexpected: %#v", s.Imports)
	}
	wantDevices := []ImportDevice{
		{Name: "alice", Portal: "webvpn.example.edu.cn", Host: "10.0.0.10", Port: 12333, Path: "/tunnel", UUID: "11111111-1111-4111-8111-111111111111"},
		{Name: "盒子", Portal: "webvpn.example.edu.cn", Host: "10.0.0.10", Port: 12333, Path: "/tunnel", UUID: "11111111-1111-4111-8111-111111111111"},
	}
	if want := buildGroupLink(defaultGroupName, wantDevices); s.GroupImport.Link != want {
		t.Fatalf("default group link = %q, want %q", s.GroupImport.Link, want)
	}

	custom := call("/api/status?group_name=" + url.QueryEscape("盒子分组"))
	if custom.GroupImport == nil || custom.GroupImport.Name != "盒子分组" {
		t.Fatalf("custom group_import unexpected: %#v", custom.GroupImport)
	}
	if want := buildGroupLink("盒子分组", wantDevices); custom.GroupImport.Link != want {
		t.Fatalf("custom group link = %q, want %q", custom.GroupImport.Link, want)
	}
	if !strings.HasPrefix(custom.GroupImport.Link, "webvpn2vpn://group?v=1&name=%E7%9B%92%E5%AD%90%E5%88%86%E7%BB%84&devices=") {
		t.Fatalf("custom group link prefix unexpected: %q", custom.GroupImport.Link)
	}

	empty := call("/api/status?group_name=")
	if empty.GroupImport == nil || empty.GroupImport.Name != defaultGroupName {
		t.Fatalf("empty group_name should fall back to default: %#v", empty.GroupImport)
	}
}

func TestSettingsFilePrecedenceAndTolerance(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.json")
	if h, ip := applySettingsFile(missing, "flag.example.edu.cn", "10.1.1.1"); h != "flag.example.edu.cn" || ip != "10.1.1.1" {
		t.Fatalf("missing file should keep flags, got %q %q", h, ip)
	}

	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	both := write("both.json", `{"webvpn_host":" file.example.edu.cn ","target_ip":" 10.2.2.2 "}`)
	if h, ip := applySettingsFile(both, "flag.example.edu.cn", "10.1.1.1"); h != "file.example.edu.cn" || ip != "10.2.2.2" {
		t.Fatalf("non-empty settings should override flags, got %q %q", h, ip)
	}
	emptyFields := write("empty.json", `{"webvpn_host":"","target_ip":"   "}`)
	if h, ip := applySettingsFile(emptyFields, "flag.example.edu.cn", "10.1.1.1"); h != "flag.example.edu.cn" || ip != "10.1.1.1" {
		t.Fatalf("empty fields should fall back to flags, got %q %q", h, ip)
	}
	onlyHost := write("host.json", `{"webvpn_host":"file.example.edu.cn","target_ip":""}`)
	if h, ip := applySettingsFile(onlyHost, "flag.example.edu.cn", "10.1.1.1"); h != "file.example.edu.cn" || ip != "10.1.1.1" {
		t.Fatalf("partial settings should override only host, got %q %q", h, ip)
	}
	onlyIP := write("ip.json", `{"webvpn_host":"","target_ip":"10.2.2.2"}`)
	if h, ip := applySettingsFile(onlyIP, "flag.example.edu.cn", "10.1.1.1"); h != "flag.example.edu.cn" || ip != "10.2.2.2" {
		t.Fatalf("partial settings should override only ip, got %q %q", h, ip)
	}
	for _, tc := range []struct{ name, body string }{
		{"corrupt.json", `{"webvpn_host":`},
		{"wrongtype.json", `{"webvpn_host":1,"target_ip":"10.2.2.2"}`},
	} {
		p := write(tc.name, tc.body)
		if h, ip := applySettingsFile(p, "flag.example.edu.cn", "10.1.1.1"); h != "flag.example.edu.cn" || ip != "10.1.1.1" {
			t.Fatalf("%s should be ignored, got %q %q", tc.name, h, ip)
		}
	}
}

func TestNormalizeAndValidateSettings(t *testing.T) {
	hostCases := []struct {
		in, want string
		ok       bool
	}{
		{"webvpn.example.edu.cn", "webvpn.example.edu.cn", true},
		{"HTTPS://WebVPN.Example.EDU.CN///", "webvpn.example.edu.cn", true},
		{"http://webvpn.example.edu.cn:8443/", "webvpn.example.edu.cn:8443", true},
		{"  webvpn.hnust.edu.cn  ", "webvpn.hnust.edu.cn", true},
		{"", "", false},
		{"   ", "", false},
		{"https://", "", false},
		{"web vpn.example.edu.cn", "", false},
		{"webvpn.example.edu.cn/path", "", false},
		{"ftp://webvpn.example.edu.cn", "", false},
		{"bad_host!", "", false},
		{"webvpn.example.edu.cn:abc", "", false},
	}
	for _, tc := range hostCases {
		got, err := normalizeVpnHost(tc.in)
		if tc.ok && (err != nil || got != tc.want) {
			t.Fatalf("normalizeVpnHost(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
		}
		if !tc.ok && (err == nil || got != "") {
			t.Fatalf("normalizeVpnHost(%q) = %q, %v; want error", tc.in, got, err)
		}
	}
	ipCases := []struct {
		in, want string
		ok       bool
	}{
		{"10.0.0.10", "10.0.0.10", true},
		{" 192.168.42.1 ", "192.168.42.1", true},
		{"myhost.local", "myhost.local", true},
		{"", "", false},
		{"   ", "", false},
		{"10.0.0.999", "", false},
		{"10.0.0", "", false},
		{"bad ip", "", false},
		{"10.0.0.1/24", "", false},
		{"host;rm", "", false},
	}
	for _, tc := range ipCases {
		got, err := validateTargetIP(tc.in)
		if tc.ok && (err != nil || got != tc.want) {
			t.Fatalf("validateTargetIP(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
		}
		if !tc.ok && (err == nil || got != "") {
			t.Fatalf("validateTargetIP(%q) = %q, %v; want error", tc.in, got, err)
		}
	}
}

// withTempHostEnv points cfgPath/settingsPath/vpnHost/targetIP at temp files
// and restores the package globals after the test.
func withTempHostEnv(t *testing.T) (cfg, settings string) {
	t.Helper()
	cfg = writeTestConfig(t, []User{
		{Name: "alice", UUID: "11111111-1111-4111-8111-111111111111"},
		{Name: "盒子", UUID: "11111111-1111-4111-8111-111111111111"},
	})
	settings = filepath.Join(t.TempDir(), "vless-admin-settings.json")
	oldCfg, oldSettings := *cfgPath, *settingsPath
	oldHost, oldIP, oldAdmin := *vpnHost, *targetIP, adminPt
	*cfgPath, *settingsPath, adminPt = cfg, settings, 8088
	*vpnHost, *targetIP = "old.example.edu.cn", "10.0.0.10"
	t.Cleanup(func() {
		*cfgPath, *settingsPath, adminPt = oldCfg, oldSettings, oldAdmin
		*vpnHost, *targetIP = oldHost, oldIP
	})
	return cfg, settings
}

func settingsRequest(method, body string, header bool) *http.Request {
	req := httptest.NewRequest(method, "/api/settings", bytes.NewBufferString(body))
	if header {
		req.Header.Set("X-Requested-With", "vless-admin")
	}
	return req
}

func TestHandleSettingsSuccessAndPersistence(t *testing.T) {
	_, settings := withTempHostEnv(t)

	req := settingsRequest(http.MethodPost, `{"webvpn_host":" HTTPS://New.Example.EDU.CN/ ","target_ip":" 192.168.50.7 "}`, true)
	rec := httptest.NewRecorder()
	handleSettings(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	var s Status
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !s.OK || s.WebVPNHost != "new.example.edu.cn" || s.TargetIP != "192.168.50.7" {
		t.Fatalf("updated status unexpected: %#v", s)
	}
	if *vpnHost != "new.example.edu.cn" || *targetIP != "192.168.50.7" {
		t.Fatalf("globals not updated: %q %q", *vpnHost, *targetIP)
	}
	if len(s.Imports) != 2 {
		t.Fatalf("imports len = %d, want 2", len(s.Imports))
	}
	for i, imp := range s.Imports {
		dl := parseDeviceLink(t, imp.Link)
		if dl.vals["portal"] != "new.example.edu.cn" || dl.vals["host"] != "192.168.50.7" ||
			dl.vals["port"] != "12333" || dl.vals["path"] != "/tunnel" ||
			dl.vals["name"] != s.Users[i].Name || dl.vals["uuid"] != s.Users[i].UUID {
			t.Fatalf("imports[%d] fields not refreshed: %#v", i, dl.vals)
		}
	}
	if s.GroupImport == nil || s.GroupImport.Count != 2 || s.GroupImport.Name != defaultGroupName {
		t.Fatalf("group_import not refreshed: %#v", s.GroupImport)
	}
	if !strings.Contains(s.GroupImport.Link, "name=%E5%85%A8%E9%83%A8%E8%AE%BE%E5%A4%87&devices=") {
		t.Fatalf("group_import link unexpected: %q", s.GroupImport.Link)
	}
	enc := strings.SplitN(s.GroupImport.Link, "&devices=", 2)[1]
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		t.Fatalf("decode group devices: %v", err)
	}
	var devices []ImportDevice
	if err := json.Unmarshal(raw, &devices); err != nil {
		t.Fatalf("unmarshal group devices: %v", err)
	}
	for i, d := range devices {
		if d.Portal != "new.example.edu.cn" || d.Host != "192.168.50.7" || d.Port != 12333 ||
			d.Path != "/tunnel" || d.UUID != s.Users[i].UUID || d.Name != s.Users[i].Name {
			t.Fatalf("group device[%d] not refreshed: %#v", i, d)
		}
	}

	rawFile, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("settings file not written: %v", err)
	}
	var persisted Settings
	if err := json.Unmarshal(rawFile, &persisted); err != nil {
		t.Fatalf("settings file invalid JSON: %v", err)
	}
	if persisted.WebVPNHost != "new.example.edu.cn" || persisted.TargetIP != "192.168.50.7" {
		t.Fatalf("persisted settings unexpected: %#v", persisted)
	}
	if _, err := os.Stat(settings + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp settings file should be gone after rename, stat err=%v", err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(settings)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf("settings file perm = %o, want 0600", perm)
		}
	}

	// A restart loads the persisted file and lets it override startup flags.
	if h, ip := applySettingsFile(settings, "flag.example.edu.cn", "10.9.9.9"); h != "new.example.edu.cn" || ip != "192.168.50.7" {
		t.Fatalf("persisted settings did not override flags on reload: %q %q", h, ip)
	}
}

func TestHandleSettingsErrorsDoNotPersist(t *testing.T) {
	_, settings := withTempHostEnv(t)
	if _, err := os.Stat(settings); !os.IsNotExist(err) {
		t.Fatalf("settings file should not exist initially: %v", err)
	}
	invalid := []struct {
		name, body, wantErr string
	}{
		{"bad json", `{"webvpn_host":`, "无效"},
		{"bad host", `{"webvpn_host":"bad host","target_ip":"10.0.0.11"}`, "WebVPN"},
		{"bad ip", `{"webvpn_host":"webvpn.example.edu.cn","target_ip":"999.1.1.1"}`, "内网主机"},
		{"empty fields", `{}`, "WebVPN"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handleSettings(rec, settingsRequest(http.MethodPost, tc.body, true))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body=%s", rec.Code, rec.Body.String())
			}
			var resp struct {
				OK    bool   `json:"ok"`
				Error string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if resp.OK || !strings.Contains(resp.Error, tc.wantErr) {
				t.Fatalf("error response = %#v, want Chinese error containing %q", resp, tc.wantErr)
			}
			if *vpnHost != "old.example.edu.cn" || *targetIP != "10.0.0.10" {
				t.Fatalf("globals changed after invalid request: %q %q", *vpnHost, *targetIP)
			}
			if _, err := os.Stat(settings); !os.IsNotExist(err) {
				t.Fatalf("settings file must not be created on invalid request: %v", err)
			}
		})
	}

	t.Run("method and header", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handleSettings(rec, settingsRequest(http.MethodGet, "", true))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET status = %d, want 405", rec.Code)
		}
		rec = httptest.NewRecorder()
		handleSettings(rec, settingsRequest(http.MethodPost, `{"webvpn_host":"webvpn.example.edu.cn","target_ip":"10.0.0.11"}`, false))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing header status = %d, want 403", rec.Code)
		}
	})

	t.Run("unauthenticated", func(t *testing.T) {
		h := basicAuth(Creds{User: "admin", Password: "secret"}, http.HandlerFunc(handleSettings))
		req := settingsRequest(http.MethodPost, `{"webvpn_host":"webvpn.example.edu.cn","target_ip":"10.0.0.11"}`, true)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
		}
		if *vpnHost != "old.example.edu.cn" || *targetIP != "10.0.0.10" {
			t.Fatalf("globals changed after unauthenticated request: %q %q", *vpnHost, *targetIP)
		}
		if _, err := os.Stat(settings); !os.IsNotExist(err) {
			t.Fatalf("settings file must not be created on unauthenticated request: %v", err)
		}
	})

	// Valid request with Basic auth succeeds and creates the settings file.
	h := basicAuth(Creds{User: "admin", Password: "secret"}, http.HandlerFunc(handleSettings))
	req := settingsRequest(http.MethodPost, `{"webvpn_host":"ok.example.edu.cn","target_ip":"10.0.0.20"}`, true)
	req.SetBasicAuth("admin", "secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated valid request status = %d, body=%s", rec.Code, rec.Body.String())
	}
	before, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("read settings after valid save: %v", err)
	}
	// An invalid request afterward must leave the file and values untouched.
	rec = httptest.NewRecorder()
	handleSettings(rec, settingsRequest(http.MethodPost, `{"webvpn_host":"bad host","target_ip":"10.0.0.99"}`, true))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid request after save status = %d, want 400", rec.Code)
	}
	after, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("settings file changed after invalid request:\n before %s\n after  %s", before, after)
	}
	if *vpnHost != "ok.example.edu.cn" || *targetIP != "10.0.0.20" {
		t.Fatalf("globals changed after invalid request: %q %q", *vpnHost, *targetIP)
	}
}

func TestHandleSettingsSaveFailure(t *testing.T) {
	withTempHostEnv(t)
	badPath := filepath.Join(t.TempDir(), "no-such-dir", "settings.json")
	*settingsPath = badPath
	rec := httptest.NewRecorder()
	handleSettings(rec, settingsRequest(http.MethodPost, `{"webvpn_host":"new.example.edu.cn","target_ip":"10.0.0.30"}`, true))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "保存设置失败") {
		t.Fatalf("response missing Chinese save error: %s", rec.Body.String())
	}
	if *vpnHost != "old.example.edu.cn" || *targetIP != "10.0.0.10" {
		t.Fatalf("globals must not change when saving fails: %q %q", *vpnHost, *targetIP)
	}
}

func TestPageUnsavedAccountStatePlaceholders(t *testing.T) {
	for _, fragment := range []string{
		"function findSavedImport(u)",
		"function importsMatchUsers()",
		"function groupImportStale()",
		"function syncImportPreview()",
		"imp.uuid === uuid && imp.name === name",
		"保存后更新",
		"保存后更新：保存账号并重启后生成导入链接",
		"账号有未保存修改，保存后更新：保存并重启后更新分组二维码与链接",
		"保存并配置客户端参数后生成导入链接",
		`id="copy-import-' + i + '"`,
		"btn.disabled = !link",
		"groupImportStale()",
	} {
		if !strings.Contains(pageHTML, fragment) {
			t.Fatalf("pageHTML missing unsaved-state fragment %q", fragment)
		}
	}
	for _, forbidden := range []string{
		"const imp = imports[i];",
		"const item = (state.imports || [])[i];",
	} {
		if strings.Contains(pageHTML, forbidden) {
			t.Fatalf("pageHTML must match saved imports by uuid/name, found positional lookup %q", forbidden)
		}
	}
}

func TestPageHasAccountManagementAndEditableSettings(t *testing.T) {
	for _, fragment := range []string{
		"客户端参数",
		"账号管理",
		"分享全部账号",
		`id="group-name"`,
		`value="全部设备"`,
		"生成分组二维码",
		"复制分组链接",
		"重新生成 UUID",
		"复制 UUID",
		"复制导入链接",
		"+ 添加账号",
		"保存账号并重启",
		`id="btn-save-settings"`,
		"/api/settings",
		`id="btn-group-link"`,
		`id="group-result"`,
		"qrSvg(gi.link)",
		"二维码生成失败",
	} {
		if !strings.Contains(pageHTML, fragment) {
			t.Fatalf("pageHTML missing %q", fragment)
		}
	}
	order := []string{"客户端参数", "账号管理", "服务端配置", "服务控制"}
	last := -1
	for _, heading := range order {
		idx := strings.Index(pageHTML, heading)
		if idx < 0 {
			t.Fatalf("pageHTML missing heading %q", heading)
		}
		if idx <= last {
			t.Fatalf("heading %q order unexpected: index %d after %d", heading, idx, last)
		}
		last = idx
	}
	if strings.Contains(pageHTML, `id="users"`) {
		t.Fatal("legacy separate user table should be merged into account cards")
	}
	for _, external := range []string{"http://", "https://", "<script src", "<img ", "<link "} {
		if strings.Contains(pageHTML, external) {
			t.Fatalf("pageHTML must not reference external resources, found %q", external)
		}
	}
}
