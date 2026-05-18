//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// externalMihomoManager manages an external mihomo TUN proxy.
// On Linux this is a stub - mihomo TUN support can be added later.
type externalMihomoManager struct {
	mu       sync.Mutex
	running  bool
	listenPort string
}

func newExternalMihomoManager() *externalMihomoManager {
	return &externalMihomoManager{}
}

func (m *externalMihomoManager) Start(listenPort string) error {
	return fmt.Errorf("TUN mode not yet implemented on Linux")
}

func (m *externalMihomoManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.running = false
	return nil
}

func (m *externalMihomoManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// ringLogWriter provides a ring buffer for log messages.
type ringLogWriter struct {
	mu     sync.Mutex
	buf    []string
	head   int
	size   int
}

func newRingLogWriter(capacity int) *ringLogWriter {
	return &ringLogWriter{
		buf: make([]string, capacity),
	}
}

func (w *ringLogWriter) Write(p []byte) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size == len(w.buf) {
		w.head = (w.head + 1) % len(w.buf)
	} else {
		w.size++
	}
	w.buf[(w.head+w.size-1)%len(w.buf)] = string(p)
	return len(p), nil
}

func (w *ringLogWriter) GetLogs() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	result := make([]string, 0, w.size)
	for i := 0; i < w.size; i++ {
		idx := (w.head + i) % len(w.buf)
		result = append(result, w.buf[idx])
	}
	return result
}

func (w *ringLogWriter) Clear() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.head = 0
	w.size = 0
}

// isProcessElevated checks if the current process is running as root on Linux.
func isProcessElevated() bool {
	return os.Geteuid() == 0
}

// markerDetail creates a formatted detail string for core markers.
func markerDetail(format string, args ...interface{}) string {
	return fmt.Sprintf(format, args...)
}

// writeCoreMarker writes a trace marker file for debugging core lifecycle events.
func writeCoreMarker(execDir, event, detail string) {
	// On Linux, markers are written to a debug file in the exec directory.
	// This is useful for troubleshooting startup issues.
	markerPath := filepath.Join(execDir, ".nova_core_markers.log")
	f, err := os.OpenFile(markerPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	timestamp := ""
	// Minimal timestamp without importing time to keep it simple
	f.WriteString(fmt.Sprintf("[%s] %s: %s\n", timestamp, event, detail))
}
