//go:build linux

package cert

import (
	"os/exec"
)

// hideWindow is a no-op on Linux since there is no window to hide
// for subprocesses in a terminal/daemon context.
func hideWindow(cmd *exec.Cmd) {
	// No-op on Linux
}

// runHiddenCommand runs a command. On Linux, commands run normally
// since there is no window system equivalent to Windows HideWindow.
func runHiddenCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	return cmd.Run()
}

// outputHiddenCommand runs a command and returns its output.
func outputHiddenCommand(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	return cmd.Output()
}

// startHiddenCommand starts a command.
func startHiddenCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	return cmd.Start()
}

// startVisibleCommand starts a command (same as hidden on Linux).
func startVisibleCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	return cmd.Start()
}

// runElevatedCommand runs a command with elevated privileges using pkexec or sudo.
func runElevatedCommand(name string, args ...string) error {
	// Try pkexec first (PolicyKit, common on desktop Linux)
	if _, err := exec.LookPath("pkexec"); err == nil {
		elevatedArgs := append([]string{name}, args...)
		cmd := exec.Command("pkexec", elevatedArgs...)
		return cmd.Run()
	}

	// Fallback to sudo
	if _, err := exec.LookPath("sudo"); err == nil {
		elevatedArgs := append([]string{name}, args...)
		cmd := exec.Command("sudo", elevatedArgs...)
		return cmd.Run()
	}

	// Last resort: try running directly (may fail if not root)
	cmd := exec.Command(name, args...)
	return cmd.Run()
}
