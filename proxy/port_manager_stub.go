//go:build !windows

package proxy

import (
	"fmt"
	"net"
	"syscall"
)

func FindProcessByPort(port int) (int, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return 0, fmt.Errorf("port %d is in use", port)
	}
	ln.Close()
	return 0, nil
}

func GetProcessNameByPID(pid int) (string, error) {
	return "", fmt.Errorf("only supported on Windows")
}

func KillProcessByPID(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}

func EnsurePortAvailable(startPort int, selfNames []string) (int, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", startPort))
	if err != nil {
		for port := startPort + 1; port <= startPort+10; port++ {
			ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err == nil {
				ln.Close()
				return port, nil
			}
		}
		return startPort, fmt.Errorf("could not find available port after 10 attempts")
	}
	ln.Close()
	return startPort, nil
}
