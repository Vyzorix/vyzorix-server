// Package capacity derives runtime limits from the host/VM instead of hard-coded
// constants. The process raises its own file-descriptor soft limit to the hard
// limit, reads the cgroup memory limit, and sizes connection, hashing, terminal
// and fan-out pools from those numbers. Explicit environment overrides still win.
package capacity

import (
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// Limits is a snapshot of the resources the process can use.
type Limits struct {
	MemBytes int64
	CPUs     int
	FDs      uint64
}

var (
	configureOnce sync.Once
	detectedOnce  sync.Once
	detected      Limits
)

// Configure raises the soft RLIMIT_NOFILE to the hard limit and, when GOMEMLIMIT
// is unset, sets the Go memory limit from the cgroup/VM memory. It is idempotent.
func Configure() {
	configureOnce.Do(func() {
		raiseFileLimit()
		applyMemoryLimit()
	})
}

func raiseFileLimit() {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rl); err != nil {
		return
	}
	if rl.Cur < rl.Max {
		rl.Cur = rl.Max
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &rl)
	}
}

func applyMemoryLimit() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	mem := cgroupMemoryLimit()
	if mem <= 0 {
		return
	}
	// Leave headroom for the kernel, page cache and non-Go mappings.
	debug.SetMemoryLimit(int64(float64(mem) * 0.85))
}

// Detect returns the current limits, reading them once per process.
func Detect() Limits {
	detectedOnce.Do(func() {
		detected = Limits{
			MemBytes: cgroupMemoryLimit(),
			CPUs:     runtime.NumCPU(),
			FDs:      fileLimit(),
		}
		if detected.MemBytes <= 0 {
			detected.MemBytes = sysinfoMemory()
		}
		if detected.CPUs <= 0 {
			detected.CPUs = 1
		}
	})
	return detected
}

// ListenBacklog returns the kernel listen backlog (net.core.somaxconn). It is
// the real ceiling on a connection burst: the process cannot raise it without
// root, so a low value shows up as refused connections under load.
func ListenBacklog() int {
	b, err := os.ReadFile("/proc/sys/net/core/somaxconn")
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return n
}

func fileLimit() uint64 {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rl); err != nil {
		return 1024
	}
	return rl.Cur
}

func sysinfoMemory() int64 {
	var info syscall.Sysinfo_t
	if err := syscall.Sysinfo(&info); err != nil {
		return 0
	}
	return int64(info.Totalram) * int64(info.Unit)
}

func cgroupMemoryLimit() int64 {
	paths := []string{
		"/sys/fs/cgroup/memory.max",                   // cgroup v2.
		"/sys/fs/cgroup/memory/memory.limit_in_bytes", // cgroup v1.
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		s := strings.TrimSpace(string(b))
		if s == "" || s == "max" {
			continue
		}
		n, err := strconv.ParseInt(s, 10, 64)
		// v1 uses a huge sentinel (~9.2e18) when unlimited.
		if err == nil && n > 0 && n < 1<<60 {
			return n
		}
	}
	return 0
}

// ConnectionBudget is the number of sockets the process should plan for: 70% of
// the file-descriptor limit, less a small reserve for DB sockets and files.
func ConnectionBudget() int {
	budget := fdConnectionBudget()
	l := Detect()
	if l.MemBytes > 0 {
		memCap := int((l.MemBytes / 2) / (64 << 10))
		if memCap > 0 && memCap < budget {
			budget = memCap
		}
	}
	return budget
}

// MaxSupportedWSConnections is the largest WebSocket estate the server is
// designed to hold. It is a supported ceiling, not a per-VM cap: the file
// descriptor limit and memory remain the real limits.
const MaxSupportedWSConnections = 500000

// fdConnectionBudget is 70% of the file-descriptor limit, less a reserve for DB
// sockets and files. It is the kernel's real ceiling on simultaneous sockets.
func fdConnectionBudget() int {
	l := Detect()
	budget := int(l.FDs * 7 / 10)
	budget -= 1024
	if budget < 1000 {
		budget = 1000
	}
	return budget
}

// MaxWSConnections is the VM-derived cap for device/dashboard WebSockets. It is
// bounded by the fd limit, not by a fixed connection count; the supported
// maximum is MaxSupportedWSConnections.
func MaxWSConnections() int {
	budget := fdConnectionBudget()
	if budget > MaxSupportedWSConnections {
		budget = MaxSupportedWSConnections
	}
	return budget
}

// MaxPTYSessions is the VM-derived cap for concurrent terminal sessions. A PTY
// relay costs more than a plain socket, so it gets half the connection budget
// and a 128 KB memory estimate.
func MaxPTYSessions() int {
	l := Detect()
	budget := ConnectionBudget() / 2
	if l.MemBytes > 0 {
		memCap := int((l.MemBytes / 2) / (128 << 10))
		if memCap > 0 && memCap < budget {
			budget = memCap
		}
	}
	if budget < 100 {
		budget = 100
	}
	return budget
}

// AuthConcurrency is how many Argon2id hashes may run at once. It is bounded by
// the memory a hash needs and by CPU count; excess logins wait in the hasher's
// queue rather than exhausting RAM.
func AuthConcurrency(argonMemoryKB uint32) int {
	l := Detect()
	if argonMemoryKB == 0 {
		argonMemoryKB = 64 * 1024
	}
	perHash := int64(argonMemoryKB) * 1024
	memCap := int((l.MemBytes / 2) / perHash)
	if memCap < 1 {
		memCap = 1
	}
	cpuCap := l.CPUs
	if cpuCap < 1 {
		cpuCap = 1
	}
	if cpuCap < memCap {
		return cpuCap
	}
	return memCap
}

// SubscriptionWorkers is the fan-out worker pool size. It scales with CPU count;
// the old fixed value of 100 was the hard ceiling that dropped events at scale.
func SubscriptionWorkers() int {
	cpus := Detect().CPUs
	if cpus < 1 {
		cpus = 1
	}
	n := cpus * 8
	if n < 64 {
		n = 64
	}
	return n
}
