//go:build linux

package sysproxy

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type SystemProxyStatus struct {
	Enabled  bool
	Server   string
	Override string
}

var (
	cachedStatus SystemProxyStatus
	lastCheck    time.Time
	cacheMu      sync.Mutex
)

// linuxProxyMethod detects the best method to configure system proxy on Linux.
// Returns "gsettings" (GNOME), "dconf" (GNOME low-level), or "manual" (unsupported).
func linuxProxyMethod() string {
	if _, err := exec.LookPath("gsettings"); err == nil {
		return "gsettings"
	}
	if _, err := exec.LookPath("dconf"); err == nil {
		return "dconf"
	}
	return "manual"
}

// runGsettings executes a gsettings command.
func runGsettings(args ...string) error {
	cmd := exec.Command("gsettings", args...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run()
}

// runDconfRead executes a dconf read command and returns the trimmed output.
func runDconfRead(key string) (string, error) {
	cmd := exec.Command("dconf", "read", key)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// runDconfWrite executes a dconf write command.
func runDconfWrite(key, value string) error {
	cmd := exec.Command("dconf", "write", key, value)
	return cmd.Run()
}

func GetSystemProxyStatus() SystemProxyStatus {
	cacheMu.Lock()
	if !lastCheck.IsZero() && time.Since(lastCheck) < 2*time.Second {
		status := cachedStatus
		cacheMu.Unlock()
		return status
	}
	cacheMu.Unlock()

	status := SystemProxyStatus{}

	switch linuxProxyMethod() {
	case "gsettings":
		status = getGsettingsStatus()
	case "dconf":
		status = getDconfStatus()
	default:
		// Cannot determine status - return empty
	}

	cacheMu.Lock()
	cachedStatus = status
	lastCheck = time.Now()
	cacheMu.Unlock()

	return status
}

func getGsettingsStatus() SystemProxyStatus {
	status := SystemProxyStatus{}

	// Check if proxy mode is 'manual'
	mode, err := exec.Command("gsettings", "get", "org.gnome.system.proxy", "mode").Output()
	if err != nil {
		return status
	}
	modeStr := strings.TrimSpace(string(mode))
	// gsettings returns quoted strings like "'manual'"
	modeStr = strings.Trim(modeStr, "'\"")
	if modeStr == "manual" {
		status.Enabled = true
	}

	// Get proxy server (host + port)
	host, err := exec.Command("gsettings", "get", "org.gnome.system.proxy.http", "host").Output()
	if err == nil {
		hostStr := strings.TrimSpace(string(host))
		hostStr = strings.Trim(hostStr, "'\"")
		if hostStr != "" && hostStr != "''" {
			port, err := exec.Command("gsettings", "get", "org.gnome.system.proxy.http", "port").Output()
			if err == nil {
				portStr := strings.TrimSpace(string(port))
				portStr = strings.Trim(portStr, "'\"")
				status.Server = hostStr + ":" + portStr
			}
		}
	}

	// Get ignore hosts
	ignoreHosts, err := exec.Command("gsettings", "get", "org.gnome.system.proxy", "ignore-hosts").Output()
	if err == nil {
		ignoreStr := strings.TrimSpace(string(ignoreHosts))
		ignoreStr = strings.Trim(ignoreStr, "[]")
		ignoreStr = strings.Trim(ignoreStr, "'\"")
		if ignoreStr != "" {
			status.Override = strings.ReplaceAll(ignoreStr, ", ", ",")
		}
	}

	return status
}

func getDconfStatus() SystemProxyStatus {
	status := SystemProxyStatus{}

	mode, err := runDconfRead("/org/gnome/system/proxy/mode")
	if err == nil {
		modeStr := strings.Trim(mode, "'\"")
		if modeStr == "'manual'" || modeStr == "manual" {
			status.Enabled = true
		}
	}

	host, err := runDconfRead("/org/gnome/system/proxy/http/host")
	if err == nil {
		hostStr := strings.Trim(host, "'\"")
		if hostStr != "" && hostStr != "''" {
			port, err := runDconfRead("/org/gnome/system/proxy/http/port")
			if err == nil {
				portStr := strings.Trim(port, "'\"")
				status.Server = hostStr + ":" + portStr
			}
		}
	}

	return status
}

func SetSystemProxy(enable bool, server string) error {
	cacheMu.Lock()
	lastCheck = time.Time{}
	cacheMu.Unlock()

	switch linuxProxyMethod() {
	case "gsettings":
		return setGsettingsProxy(enable, server)
	case "dconf":
		return setDconfProxy(enable, server)
	default:
		return fmt.Errorf("[sysproxy] no system proxy configuration tool found (install gsettings or dconf)")
	}
}

func setGsettingsProxy(enable bool, server string) error {
	if enable {
		if server == "" {
			return fmt.Errorf("[sysproxy] server cannot be empty when enabling proxy")
		}

		// Parse server into host and port
		host := "127.0.0.1"
		port := "8080"
		if idx := strings.LastIndex(server, ":"); idx != -1 {
			host = server[:idx]
			port = server[idx+1:]
		}

		// Set mode to manual
		if err := runGsettings("set", "org.gnome.system.proxy", "mode", "manual"); err != nil {
			return fmt.Errorf("[sysproxy] failed to set proxy mode: %w", err)
		}

		// Set HTTP proxy host and port
		if err := runGsettings("set", "org.gnome.system.proxy.http", "host", host); err != nil {
			return fmt.Errorf("[sysproxy] failed to set proxy host: %w", err)
		}
		if err := runGsettings("set", "org.gnome.system.proxy.http", "port", port); err != nil {
			return fmt.Errorf("[sysproxy] failed to set proxy port: %w", err)
		}

		// Set HTTPS proxy (same as HTTP)
		if err := runGsettings("set", "org.gnome.system.proxy.https", "host", host); err != nil {
			return fmt.Errorf("[sysproxy] failed to set HTTPS proxy host: %w", err)
		}
		if err := runGsettings("set", "org.gnome.system.proxy.https", "port", port); err != nil {
			return fmt.Errorf("[sysproxy] failed to set HTTPS proxy port: %w", err)
		}

		// Set ignore hosts (bypass proxy for local addresses)
		if err := runGsettings("set", "org.gnome.system.proxy", "ignore-hosts", "['localhost', '127.0.0.0/8', '::1']"); err != nil {
			fmt.Printf("[sysproxy] warning: failed to set ignore-hosts: %v\n", err)
		}

		fmt.Printf("[sysproxy] System proxy enabled via gsettings: %s\n", server)
	} else {
		// Disable proxy
		if err := runGsettings("set", "org.gnome.system.proxy", "mode", "none"); err != nil {
			return fmt.Errorf("[sysproxy] failed to disable proxy: %w", err)
		}
		fmt.Println("[sysproxy] System proxy disabled via gsettings")
	}

	return nil
}

func setDconfProxy(enable bool, server string) error {
	if enable {
		if server == "" {
			return fmt.Errorf("[sysproxy] server cannot be empty when enabling proxy")
		}

		host := "127.0.0.1"
		port := "8080"
		if idx := strings.LastIndex(server, ":"); idx != -1 {
			host = server[:idx]
			port = server[idx+1:]
		}

		// dconf requires GVariant-style values
		if err := runDconfWrite("/org/gnome/system/proxy/mode", "'manual'"); err != nil {
			return fmt.Errorf("[sysproxy] failed to set proxy mode: %w", err)
		}
		if err := runDconfWrite("/org/gnome/system/proxy/http/host", fmt.Sprintf("'%s'", host)); err != nil {
			return fmt.Errorf("[sysproxy] failed to set proxy host: %w", err)
		}
		if err := runDconfWrite("/org/gnome/system/proxy/http/port", port); err != nil {
			return fmt.Errorf("[sysproxy] failed to set proxy port: %w", err)
		}
		if err := runDconfWrite("/org/gnome/system/proxy/https/host", fmt.Sprintf("'%s'", host)); err != nil {
			return fmt.Errorf("[sysproxy] failed to set HTTPS proxy host: %w", err)
		}
		if err := runDconfWrite("/org/gnome/system/proxy/https/port", port); err != nil {
			return fmt.Errorf("[sysproxy] failed to set HTTPS proxy port: %w", err)
		}

		fmt.Printf("[sysproxy] System proxy enabled via dconf: %s\n", server)
	} else {
		if err := runDconfWrite("/org/gnome/system/proxy/mode", "'none'"); err != nil {
			return fmt.Errorf("[sysproxy] failed to disable proxy: %w", err)
		}
		fmt.Println("[sysproxy] System proxy disabled via dconf")
	}

	return nil
}

func EnableSystemProxy(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("[sysproxy] invalid port: %d", port)
	}
	server := fmt.Sprintf("127.0.0.1:%d", port)
	return SetSystemProxy(true, server)
}

func DisableSystemProxy() error {
	return SetSystemProxy(false, "")
}

var (
	originalProxySettings   *SystemProxyStatus
	originalProxySettingsMu sync.Mutex
)

func SaveOriginalProxySettings() error {
	status := GetSystemProxyStatus()
	originalProxySettingsMu.Lock()
	originalProxySettings = &status
	originalProxySettingsMu.Unlock()
	return nil
}

func SetOriginalProxySettings(status SystemProxyStatus) {
	copy := status
	originalProxySettingsMu.Lock()
	originalProxySettings = &copy
	originalProxySettingsMu.Unlock()
}

func RestoreOriginalProxySettings() error {
	originalProxySettingsMu.Lock()
	settings := originalProxySettings
	originalProxySettingsMu.Unlock()

	if settings == nil {
		// No original settings saved - force disable
		return SetSystemProxy(false, "")
	}

	return SetSystemProxy(settings.Enabled, settings.Server)
}

// SetSystemProxyManual opens the system network proxy settings UI.
// On Linux with GNOME desktop, this opens the settings panel.
func SetSystemProxyManual() error {
	// Try GNOME settings panel first
	if _, err := exec.LookPath("gnome-control-center"); err == nil {
		cmd := exec.Command("gnome-control-center", "network")
		return cmd.Start()
	}

	// Try xdg-open for the network settings URL
	if _, err := exec.LookPath("xdg-open"); err == nil {
		cmd := exec.Command("xdg-open", "gnome-control-center://network")
		return cmd.Start()
	}

	return fmt.Errorf("[sysproxy] no system settings launcher available")
}
