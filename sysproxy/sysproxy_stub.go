//go:build !windows && !linux

package sysproxy

import (
	"fmt"
	"sync"
)

type SystemProxyStatus struct {
	Enabled  bool
	Server   string
	Override string
}

var (
	originalProxySettings   *SystemProxyStatus
	originalProxySettingsMu sync.Mutex
)

func GetSystemProxyStatus() SystemProxyStatus {
	return SystemProxyStatus{}
}

func SetSystemProxy(enable bool, server string) error {
	return fmt.Errorf("[sysproxy] system proxy configuration is not supported on this platform")
}

func EnableSystemProxy(port int) error {
	return fmt.Errorf("[sysproxy] system proxy configuration is not supported on this platform")
}

func DisableSystemProxy() error {
	return fmt.Errorf("[sysproxy] system proxy configuration is not supported on this platform")
}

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
		return SetSystemProxy(false, "")
	}

	return SetSystemProxy(settings.Enabled, settings.Server)
}

func SetSystemProxyManual() error {
	return fmt.Errorf("[sysproxy] system proxy settings UI is not available on this platform")
}
