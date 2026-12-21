// SPDX-License-Identifier: GPL-3.0-only
//
// vless-admin: a small web admin panel for a sing-box VLESS+WebSocket server.
// It serves an HTML page and a JSON API protected by HTTP Basic auth, edits the
// sing-box config (listen port, WebSocket path, users) and restarts a service script.
package main

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	cfgPath  = flag.String("config", "/etc/sing-box-ws-config.json", "sing-box ws server config")
	svcPath  = flag.String("service", "/etc/init.d/sing-box-ws", "procd service script")
	authPath = flag.String("auth", "/etc/vless-admin.json", "basic auth credentials file")
	listen   = flag.String("listen", "127.0.0.1:8088", "admin listen address (use a LAN IP for remote access)")
	vpnHost  = flag.String("webvpn-host", "", "WebVPN host shown in the client parameters card")
	targetIP = flag.String("target-ip", "", "campus-network IP of the host running sing-box")
)

type User struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

type State struct {
	Port  int    `json:"port"`
	Path  string `json:"path"`
	Users []User `json:"users"`
}

type Addr struct {
	Iface string `json:"iface"`
	IP    string `json:"ip"`
}

type ImportLink struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
	Link string `json:"link"`
}

type ImportDevice struct {
	Name   string `json:"name"`
	Portal string `json:"portal"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Path   string `json:"path"`
	UUID   string `json:"uuid"`
}

type GroupImport struct {
	Name  string `json:"name"`
	Link  string `json:"link"`
	Count int    `json:"count"`
}

type Status struct {
	OK          bool         `json:"ok"`
	Running     bool         `json:"running"`
	Port        int          `json:"port"`
	Path        string       `json:"path"`
	Users       []User       `json:"users"`
	Addrs       []Addr       `json:"addresses"`
	TargetIP    string       `json:"target_ip,omitempty"`
	WebVPNHost  string       `json:"webvpn_host,omitempty"`
	Imports     []ImportLink `json:"imports"`
	GroupImport *GroupImport `json:"group_import"`
	Error       string       `json:"error,omitempty"`
}

type Creds struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

var (
	reUUID  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	rePath  = regexp.MustCompile(`^/[A-Za-z0-9_\-./]{1,63}$`)
	reName  = regexp.MustCompile(`^[\p{L}\p{N}_.\- ]{1,32}$`)
	adminPt int
)

func main() {
	flag.Parse()
	if _, p, err := net.SplitHostPort(*listen); err == nil {
		fmt.Sscanf(p, "%d", &adminPt)
	}
	*vpnHost, *targetIP = applySettingsFile(*settingsPath, *vpnHost, *targetIP)
	creds := loadCreds()
	log.Printf("vless-admin listening on %s", *listen)

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/api/status", handleStatus)
	mux.HandleFunc("/api/config", handleConfig)
	mux.HandleFunc("/api/users", handleUsers)
	mux.HandleFunc("/api/service", handleService)
	mux.HandleFunc("/api/settings", handleSettings)

	srv := &http.Server{
		Addr:              *listen,
		Handler:           basicAuth(creds, mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Fatal(srv.ListenAndServe())
}

func loadCreds() Creds {
	b, err := os.ReadFile(*authPath)
	if err != nil {
		log.Fatalf("read auth file: %v", err)
	}
	var c Creds
	if err := json.Unmarshal(b, &c); err != nil || c.User == "" || c.Password == "" {
		log.Fatalf("invalid auth file %s", *authPath)
	}
	return c
}

func basicAuth(c Creds, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		uOK := subtle.ConstantTimeCompare([]byte(u), []byte(c.User)) == 1
		pOK := subtle.ConstantTimeCompare([]byte(p), []byte(c.Password)) == 1
		if !ok || !uOK || !pOK {
			w.Header().Set("WWW-Authenticate", `Basic realm="VLESS Admin"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func readRoot() (map[string]interface{}, error) {
	b, err := os.ReadFile(*cfgPath)
	if err != nil {
		return nil, err
	}
	var root map[string]interface{}
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, err
	}
	return root, nil
}

func firstInbound(root map[string]interface{}) (map[string]interface{}, error) {
	arr, ok := root["inbounds"].([]interface{})
	if !ok || len(arr) == 0 {
		return nil, errors.New("config has no inbounds")
	}
	inb, ok := arr[0].(map[string]interface{})
	if !ok {
		return nil, errors.New("invalid first inbound")
	}
	return inb, nil
}

func loadState() (*State, error) {
	root, err := readRoot()
	if err != nil {
		return nil, err
	}
	inb, err := firstInbound(root)
	if err != nil {
		return nil, err
	}
	st := &State{}
	if f, ok := inb["listen_port"].(float64); ok {
		st.Port = int(f)
	}
	if tr, ok := inb["transport"].(map[string]interface{}); ok {
		st.Path, _ = tr["path"].(string)
	}
	if users, ok := inb["users"].([]interface{}); ok {
		for _, u := range users {
			if m, ok := u.(map[string]interface{}); ok {
				name, _ := m["name"].(string)
				id, _ := m["uuid"].(string)
				st.Users = append(st.Users, User{Name: name, UUID: id})
			}
		}
	}
	return st, nil
}

func saveState(st *State) error {
	root, err := readRoot()
	if err != nil {
		return err
	}
	inb, err := firstInbound(root)
	if err != nil {
		return err
	}
	inb["listen_port"] = st.Port
	tr, ok := inb["transport"].(map[string]interface{})
	if !ok {
		tr = map[string]interface{}{"type": "ws"}
		inb["transport"] = tr
	}
	tr["type"] = "ws"
	tr["path"] = st.Path
	users := make([]interface{}, 0, len(st.Users))
	for _, u := range st.Users {
		users = append(users, map[string]interface{}{"name": u.Name, "uuid": u.UUID})
	}
	inb["users"] = users

	b, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	tmp := *cfgPath + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, *cfgPath)
}

func portListening(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 400*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func runService(action string) (string, error) {
	cmd := exec.Command(*svcPath, action)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		return msg, fmt.Errorf("%s: %v %s", action, err, msg)
	}
	return msg, nil
}

// encodeImportValue percent-encodes a query value per SR-01: UTF-8 bytes,
// only unreserved characters A-Z a-z 0-9 - . _ ~ are kept; everything else
// (including space) becomes %XX with uppercase hex.
func encodeImportValue(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0F])
	}
	return b.String()
}

func buildImportLink(name, portal, host string, port int, path, uuid string) string {
	return "webvpn2vpn://device?v=1" +
		"&name=" + encodeImportValue(name) +
		"&portal=" + encodeImportValue(portal) +
		"&host=" + encodeImportValue(host) +
		"&port=" + strconv.Itoa(port) +
		"&path=" + encodeImportValue(path) +
		"&uuid=" + encodeImportValue(uuid)
}

const defaultGroupName = "全部设备"

func normalizeGroupName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return defaultGroupName
	}
	return name
}

// buildGroupLink builds the SR-01@r2 group share link. devices must be
// non-empty; the JSON array is compact UTF-8 with the fixed key order
// name,portal,host,port,path,uuid and is encoded as unpadded base64url.
func buildGroupLink(name string, devices []ImportDevice) string {
	if len(devices) == 0 {
		return ""
	}
	b, err := json.Marshal(devices)
	if err != nil {
		return ""
	}
	name = normalizeGroupName(name)
	return "webvpn2vpn://group?v=1" +
		"&name=" + encodeImportValue(name) +
		"&devices=" + base64.RawURLEncoding.EncodeToString(b)
}

func buildGroupImport(st *State, portal, host, groupName string) *GroupImport {
	if portal == "" || host == "" || len(st.Users) == 0 {
		return nil
	}
	devices := make([]ImportDevice, 0, len(st.Users))
	for _, u := range st.Users {
		devices = append(devices, ImportDevice{
			Name:   u.Name,
			Portal: portal,
			Host:   host,
			Port:   st.Port,
			Path:   st.Path,
			UUID:   u.UUID,
		})
	}
	link := buildGroupLink(groupName, devices)
	if link == "" {
		return nil
	}
	return &GroupImport{
		Name:  normalizeGroupName(groupName),
		Link:  link,
		Count: len(devices),
	}
}

func selectImportHost(target string, addrs []Addr) string {
	if target != "" {
		return target
	}
	for _, a := range addrs {
		ip := net.ParseIP(a.IP)
		if ip != nil && ip.To4() != nil && !ip.IsLoopback() {
			return a.IP
		}
	}
	return ""
}

func buildImports(st *State, addrs []Addr) []ImportLink {
	imports := make([]ImportLink, 0, len(st.Users))
	if *vpnHost == "" {
		return imports
	}
	host := selectImportHost(*targetIP, addrs)
	if host == "" {
		return imports
	}
	for _, u := range st.Users {
		imports = append(imports, ImportLink{
			Name: u.Name,
			UUID: u.UUID,
			Link: buildImportLink(u.Name, *vpnHost, host, st.Port, st.Path, u.UUID),
		})
	}
	return imports
}

func currentStatus(st *State) Status {
	return currentStatusWithGroupName(st, defaultGroupName)
}

func currentStatusWithGroupName(st *State, groupName string) Status {
	s := Status{
		OK:         true,
		Port:       st.Port,
		Path:       st.Path,
		Users:      st.Users,
		TargetIP:   *targetIP,
		WebVPNHost: *vpnHost,
	}
	if s.Users == nil {
		s.Users = []User{}
	}
	s.Running = st.Port > 0 && portListening(st.Port)
	s.Addrs = listAddrs()
	s.Imports = buildImports(st, s.Addrs)
	host := selectImportHost(*targetIP, s.Addrs)
	s.GroupImport = buildGroupImport(st, *vpnHost, host, groupName)
	return s
}

func listAddrs() []Addr {
	var out []Addr
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagLoopback != 0 || ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip.To4() == nil {
				continue
			}
			out = append(out, Addr{Iface: ifc.Name, IP: ip.String()})
		}
	}
	return out
}

func validate(st *State) error {
	if st.Port < 1024 || st.Port > 65535 {
		return errors.New("端口必须是 1024–65535")
	}
	if st.Port == adminPt {
		return fmt.Errorf("端口不能与管理页端口 %d 冲突", adminPt)
	}
	if !rePath.MatchString(st.Path) || strings.Contains(st.Path, "..") {
		return errors.New("WS 路径须以 / 开头，只能含字母数字 _ - . /，长度 ≤ 64")
	}
	if len(st.Users) == 0 || len(st.Users) > 32 {
		return errors.New("用户数量须为 1–32 个")
	}
	seenUUID := map[string]bool{}
	seenName := map[string]bool{}
	for i := range st.Users {
		u := &st.Users[i]
		u.Name = strings.TrimSpace(u.Name)
		u.UUID = strings.TrimSpace(u.UUID)
		if !reName.MatchString(u.Name) {
			return fmt.Errorf("第 %d 个用户名称无效", i+1)
		}
		if !reUUID.MatchString(u.UUID) {
			return fmt.Errorf("用户 %s 的 UUID 格式无效", u.Name)
		}
		if seenUUID[u.UUID] {
			return fmt.Errorf("UUID 重复：%s", u.UUID)
		}
		if seenName[u.Name] {
			return fmt.Errorf("用户名重复：%s", u.Name)
		}
		seenUUID[u.UUID] = true
		seenName[u.Name] = true
	}
	return nil
}

// applyAndRestart validates, saves and restarts the sing-box ws service, waiting for the port.
func applyAndRestart(st *State) (Status, error) {
	if err := validate(st); err != nil {
		return Status{OK: false, Error: err.Error(), Imports: []ImportLink{}}, err
	}
	if err := saveState(st); err != nil {
		return Status{OK: false, Error: err.Error(), Imports: []ImportLink{}}, err
	}
	if _, err := runService("restart"); err != nil {
		return Status{OK: false, Error: "服务重启失败: " + err.Error(), Port: st.Port, Path: st.Path, Users: st.Users, Imports: []ImportLink{}}, err
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if portListening(st.Port) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	s := currentStatus(st)
	if !s.Running {
		s.OK = false
		s.Error = "服务已重启但端口未监听"
		return s, errors.New(s.Error)
	}
	return s, nil
}

func requirePost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{"ok": false, "error": "POST only"})
		return false
	}
	if r.Header.Get("X-Requested-With") != "vless-admin" {
		writeJSON(w, http.StatusForbidden, map[string]interface{}{"ok": false, "error": "missing X-Requested-With"})
		return false
	}
	return true
}

func decodeBody(r *http.Request, v interface{}) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

func statusFromDisk(w http.ResponseWriter) {
	statusFromDiskWithGroupName(w, defaultGroupName)
}

func statusFromDiskWithGroupName(w http.ResponseWriter, groupName string) {
	st, err := loadState()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, Status{OK: false, Error: err.Error(), Imports: []ImportLink{}})
		return
	}
	writeJSON(w, http.StatusOK, currentStatusWithGroupName(st, groupName))
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, pageHTML)
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	statusFromDiskWithGroupName(w, r.URL.Query().Get("group_name"))
}

func handleConfig(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	st, err := loadState()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	var req struct {
		Port int    `json:"port"`
		Path string `json:"path"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "bad json"})
		return
	}
	st.Port = req.Port
	st.Path = strings.TrimSpace(req.Path)
	res, err := applyAndRestart(st)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func handleUsers(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	st, err := loadState()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	var req struct {
		Users []User `json:"users"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "bad json"})
		return
	}
	st.Users = req.Users
	res, err := applyAndRestart(st)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func handleService(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	st, err := loadState()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "bad json"})
		return
	}
	switch req.Action {
	case "start", "restart", "stop":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "action must be start/restart/stop"})
		return
	}
	if _, err := runService(req.Action); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	deadline := time.Now().Add(4 * time.Second)
	for req.Action != "stop" && time.Now().Before(deadline) {
		if portListening(st.Port) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if req.Action == "stop" {
		time.Sleep(500 * time.Millisecond)
	}
	writeJSON(w, http.StatusOK, currentStatus(st))
}
