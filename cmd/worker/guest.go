package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"

	s "github.com/MKmasterg/ssh-portfolio-public/internal/session"
)

func (w *worker) createGuest(ctx context.Context, name string, terminal s.OpenRequest) error {
	memoryLimit := 128 * 1024 * 1024
	const taskLimit = 128
	ulimits := []map[string]any{{"Name": "fsize", "Soft": 16 << 20, "Hard": 16 << 20}}
	if w.runtime == "runsc" {
		// The cgroup also accounts for the Sentry. Leave room for the dashboard's editors and previews.
		memoryLimit = 256 * 1024 * 1024
		// The host PID limit counts Sentry threads. Also bound workloads within the sandbox.
		ulimits = append(ulimits, map[string]any{"Name": "nproc", "Soft": taskLimit, "Hard": taskLimit})
	}
	config := map[string]any{
		"Image": w.image,
		"User":  "10001:10001",
		"Env": []string{
			"HOME=/home/guest",
			"TERM=" + terminal.Term,
			"PATH=/usr/local/bin:/usr/bin:/bin",
			"PORTFOLIO_ROWS=" + strconv.Itoa(terminal.Rows),
			"PORTFOLIO_COLS=" + strconv.Itoa(terminal.Cols),
		},
		"Tty":       true,
		"OpenStdin": true,
		"Labels":    map[string]string{installationLabel: w.installation},
		"HostConfig": map[string]any{
			"NetworkMode":    "none",
			"IpcMode":        "none",
			"ReadonlyRootfs": true,
			"CapDrop":        []string{"ALL"},
			"SecurityOpt":    []string{"no-new-privileges"},
			"NanoCpus":       500_000_000,
			"Memory":         memoryLimit,
			"MemorySwap":     memoryLimit,
			"PidsLimit":      taskLimit,
			"Ulimits":        ulimits,
			"Init":           true,
			"ConsoleSize":    []int{terminal.Rows, terminal.Cols},
			"LogConfig":      map[string]string{"Type": "none"},
			"RestartPolicy":  map[string]string{"Name": "no"},
			"Runtime":        w.runtime,
			"Tmpfs": map[string]string{
				"/tmp": "rw,nosuid,nodev,size=64m,nr_inodes=8192,uid=10001,gid=10001,mode=0700",
			},
		},
	}
	if w.projectCache != "" {
		host := config["HostConfig"].(map[string]any)
		host["Mounts"] = []map[string]any{{"Type": "bind", "Source": w.projectCache, "Target": "/project-cache", "ReadOnly": true}}
	}
	payload, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return w.call(ctx, "POST", "/containers/create?name="+name, bytes.NewReader(payload), nil)
}
