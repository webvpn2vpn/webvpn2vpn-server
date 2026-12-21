// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
)

var settingsPath = flag.String("settings", "/etc/vless-admin-settings.json", "persisted admin settings file (webvpn_host, target_ip)")

type Settings struct {
	WebVPNHost string `json:"webvpn_host"`
	TargetIP   string `json:"target_ip"`
}

var (
	reVpnHost  = regexp.MustCompile(`^[a-z0-9.-]+(:\d+)?$`)
	reTargetIP = regexp.MustCompile(`^[A-Za-z0-9.:\-]+$`)
)

func loadSettings(path string) (Settings, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, err
	}
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// resolveSettings lets non-empty persisted fields override startup flags;
// empty fields keep the flag values.
func resolveSettings(flagHost, flagIP string, s Settings) (string, string) {
	host, ip := flagHost, flagIP
	if v := strings.TrimSpace(s.WebVPNHost); v != "" {
		host = v
	}
	if v := strings.TrimSpace(s.TargetIP); v != "" {
		ip = v
	}
	return host, ip
}

// applySettingsFile loads the settings file and resolves effective values.
// A missing or unreadable/corrupt file is ignored with a log line.
func applySettingsFile(path, flagHost, flagIP string) (string, string) {
	s, err := loadSettings(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("settings file %s ignored: %v", path, err)
		}
		return flagHost, flagIP
	}
	return resolveSettings(flagHost, flagIP, s)
}

func normalizeVpnHost(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.TrimPrefix(v, "http://")
	v = strings.TrimPrefix(v, "https://")
	v = strings.TrimRight(v, "/")
	if v == "" || !reVpnHost.MatchString(v) {
		return "", errors.New("WebVPN 域名格式无效（示例：webvpn.example.edu.cn）")
	}
	return v, nil
}

func isDigitsAndDots(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if (s[i] < '0' || s[i] > '9') && s[i] != '.' {
			return false
		}
	}
	return true
}

func validateTargetIP(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || !reTargetIP.MatchString(v) {
		return "", errors.New("内网主机 IP 格式无效（示例：10.0.0.10）")
	}
	if isDigitsAndDots(v) {
		ip := net.ParseIP(v)
		if ip == nil || ip.To4() == nil {
			return "", errors.New("内网主机 IP 格式无效（示例：10.0.0.10）")
		}
	}
	return v, nil
}

func saveSettings(path string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func handleSettings(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req Settings
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "请求 JSON 格式无效"})
		return
	}
	host, err := normalizeVpnHost(req.WebVPNHost)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	ip, err := validateTargetIP(req.TargetIP)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": err.Error()})
		return
	}
	s := Settings{WebVPNHost: host, TargetIP: ip}
	if err := saveSettings(*settingsPath, s); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": "保存设置失败: " + err.Error()})
		return
	}
	*vpnHost = host
	*targetIP = ip
	statusFromDisk(w)
}
