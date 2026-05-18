//go:build linux

package proxy

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const tcpEntriesStateEstablished = "01"

var (
	procNameMu   sync.Mutex
	procNameCache = map[int32]string{}
	lastProcEnum  = time.Now()
)

// tcpFetcher reads /proc/net/tcp and /proc/net/tcp6 to map local ports
// to PIDs for connections whose remote port matches the proxy port.
func newTCPFetcher(proxyPort int) func() (map[string]int32, error) {
	return func() (map[string]int32, error) {
		if time.Since(lastProcEnum) > 15*time.Second {
			enumerateProcesses()
			lastProcEnum = time.Now()
		}

		portMap, err := fetchTCPConnections(proxyPort)
		if err != nil {
			return nil, err
		}

		return portMap, nil
	}
}

// fetchTCPConnections parses /proc/net/tcp{,6} and returns a map of
// local port (string) -> PID for established connections to the proxy port.
func fetchTCPConnections(proxyPort int) (map[string]int32, error) {
	result := make(map[string]int32)

	// Parse both IPv4 and IPv6 TCP tables
	files := []string{"/proc/net/tcp", "/proc/net/tcp6"}
	for _, f := range files {
		entries, err := parseProcNetTCP(f)
		if err != nil {
			// /proc/net/tcp6 may not exist on some systems
			continue
		}
		for _, entry := range entries {
			if entry.remotePort == uint16(proxyPort) && entry.state == tcpEntriesStateEstablished {
				pid, err := inodeToPID(entry.inode)
				if err == nil && pid > 0 {
					portKey := fmt.Sprintf("%d", entry.localPort)
					// Don't overwrite - first match wins
					if _, exists := result[portKey]; !exists {
						result[portKey] = pid
					}
				}
			}
		}
	}

	return result, nil
}

type tcpEntry struct {
	localPort  uint16
	remotePort uint16
	state      string
	inode      string
}

// parseProcNetTCP parses a /proc/net/tcp or /proc/net/tcp6 file.
// Format: sl local_address remote_address st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode
func parseProcNetTCP(path string) ([]tcpEntry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var entries []tcpEntry
	scanner := bufio.NewScanner(file)

	// Skip header line
	if scanner.Scan() {
		// header line discarded
	}

	for scanner.Scan() {
		line := strings.Fields(scanner.Text())
		if len(line) < 10 {
			continue
		}

		// local_address is field[1], format: hexIP:hexPort
		localParts := strings.Split(line[1], ":")
		if len(localParts) != 2 {
			continue
		}
		localPort, err := strconv.ParseUint(localParts[1], 16, 16)
		if err != nil {
			continue
		}

		// remote_address is field[2], format: hexIP:hexPort
		remoteParts := strings.Split(line[2], ":")
		if len(remoteParts) != 2 {
			continue
		}
		remotePort, err := strconv.ParseUint(remoteParts[1], 16, 16)
		if err != nil {
			continue
		}

		// state is field[3]
		state := strings.TrimSpace(line[3])

		// inode is field[9]
		inode := strings.TrimSpace(line[9])

		entries = append(entries, tcpEntry{
			localPort:  uint16(localPort),
			remotePort: uint16(remotePort),
			state:      state,
			inode:      inode,
		})
	}

	return entries, scanner.Err()
}

// inodeToPID finds the PID that owns a given socket inode by scanning /proc/[pid]/fd/.
func inodeToPID(inode string) (int32, error) {
	// Skip inode 0 (unconnected sockets)
	if inode == "0" {
		return 0, fmt.Errorf("inode is 0")
	}

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}

	targetSocket := "socket:[" + inode + "]"

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// Check if the directory name is a PID (numeric)
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}

		fdPath := filepath.Join("/proc", entry.Name(), "fd")
		fds, err := os.ReadDir(fdPath)
		if err != nil {
			// Process may have exited or no permission
			continue
		}

		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdPath, fd.Name()))
			if err != nil {
				continue
			}
			if link == targetSocket {
				pid, err := strconv.ParseInt(entry.Name(), 10, 32)
				if err != nil {
					continue
				}
				return int32(pid), nil
			}
		}
	}

	return 0, fmt.Errorf("no process found for inode %s", inode)
}

// enumerateProcesses scans /proc for all running processes and caches their names.
func enumerateProcesses() {
	procNameMu.Lock()
	defer procNameMu.Unlock()

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}

	activePids := make(map[int32]bool)

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.ParseInt(entry.Name(), 10, 32)
		if err != nil {
			continue
		}
		pid32 := int32(pid)
		activePids[pid32] = true

		if _, exists := procNameCache[pid32]; exists {
			continue
		}

		// Try /proc/[pid]/comm first (short process name)
		name := readProcComm(pid32)
		if name == "" {
			// Fallback to /proc/[pid]/cmdline
			name = readProcCmdline(pid32)
		}
		if name != "" {
			procNameCache[pid32] = strings.ToLower(name)
		}
	}

	// Clean up stale cache entries (PIDs no longer running)
	for pid := range procNameCache {
		if !activePids[pid] {
			delete(procNameCache, pid)
		}
	}
}

// readProcComm reads the process name from /proc/[pid]/comm.
func readProcComm(pid int32) string {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(int(pid)), "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// readProcCmdline reads the process name from /proc/[pid]/cmdline.
func readProcCmdline(pid int32) string {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(int(pid)), "cmdline"))
	if err != nil {
		return ""
	}
	// /proc/[pid]/cmdline is null-byte separated; first element is the executable path
	parts := strings.SplitN(string(data), "\x00", 2)
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	// Extract just the binary name from the full path
	base := filepath.Base(parts[0])
	return base
}

// getAllProcessPIDs returns all cached process PIDs (enumerated from /proc).
func getAllProcessPIDs() []int32 {
	procNameMu.Lock()
	defer procNameMu.Unlock()
	pids := make([]int32, 0, len(procNameCache))
	for pid := range procNameCache {
		pids = append(pids, int32(pid))
	}
	return pids
}
