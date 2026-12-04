package engine

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// GPU is a snapshot from nvidia-smi (zero value when unavailable).
type GPU struct {
	Name        string `json:"name"`
	Driver      string `json:"driver"`
	MemTotalMiB int    `json:"mem_total_mib"`
	MemUsedMiB  int    `json:"mem_used_mib"`
	TempC       int    `json:"temp_c"`
	Utilization int    `json:"utilization"`
}

// QueryGPU runs nvidia-smi for the given device index.
func QueryGPU(ctx context.Context, device int) (GPU, bool) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=name,driver_version,memory.total,memory.used,temperature.gpu,utilization.gpu",
		"--format=csv,noheader,nounits", "-i", strconv.Itoa(device))
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return GPU{}, false
	}
	f := strings.Split(strings.TrimSpace(string(out)), ",")
	if len(f) < 6 {
		return GPU{}, false
	}
	atoi := func(s string) int { v, _ := strconv.Atoi(strings.TrimSpace(s)); return v }
	return GPU{
		Name:        strings.TrimSpace(f[0]),
		Driver:      strings.TrimSpace(f[1]),
		MemTotalMiB: atoi(f[2]),
		MemUsedMiB:  atoi(f[3]),
		TempC:       atoi(f[4]),
		Utilization: atoi(f[5]),
	}, true
}
