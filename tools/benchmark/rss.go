package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type peakRSS struct {
	GatewayKiB    int64 `json:"gateway_kib"`
	DescendantKiB int64 `json:"all_descendants_combined_kib"`
	Samples       int   `json:"samples"`
}

type procSample struct {
	parent   int
	start    string
	resident int64
}

func readProc(pid string) (procSample, error) {
	data, err := os.ReadFile("/proc/" + pid + "/stat")
	if err != nil {
		return procSample{}, err
	}
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		return procSample{}, fmt.Errorf("invalid process stat for PID %s", pid)
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 22 {
		return procSample{}, fmt.Errorf("truncated process stat for PID %s", pid)
	}
	parent, parentErr := strconv.Atoi(fields[1])
	pages, rssErr := strconv.ParseInt(fields[21], 10, 64)
	if parentErr != nil || rssErr != nil || pages < 0 {
		return procSample{}, fmt.Errorf("invalid PPID or RSS for PID %s", pid)
	}
	return procSample{parent: parent, start: fields[19], resident: pages * int64(os.Getpagesize()/1024)}, nil
}

func startRSSSampling(pid int) (func() *peakRSS, error) {
	root, err := readProc(strconv.Itoa(pid))
	if err != nil {
		return nil, err
	}
	stop, done := make(chan struct{}), make(chan struct{})
	peak := &peakRSS{GatewayKiB: root.resident, Samples: 1}
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				current, err := readProc(strconv.Itoa(pid))
				if err != nil || current.start != root.start {
					return
				}
				type rssChild struct {
					id       int
					resident int64
				}
				children := make(map[int][]rssChild)
				entries, err := os.ReadDir("/proc")
				if err != nil {
					continue
				}
				for _, entry := range entries {
					id, err := strconv.Atoi(entry.Name())
					if err != nil || id == pid {
						continue
					}
					stat, err := readProc(entry.Name())
					if err == nil {
						children[stat.parent] = append(children[stat.parent], rssChild{id: id, resident: stat.resident})
					}
				}
				var rss int64
				queue := []int{pid}
				seen := map[int]bool{pid: true}
				for len(queue) > 0 {
					id := queue[0]
					queue = queue[1:]
					for _, child := range children[id] {
						if !seen[child.id] {
							seen[child.id] = true
							queue = append(queue, child.id)
							rss += child.resident
						}
					}
				}
				peak.GatewayKiB = max(peak.GatewayKiB, current.resident)
				peak.DescendantKiB = max(peak.DescendantKiB, rss)
				peak.Samples++
			}
		}
	}()
	return sync.OnceValue(func() *peakRSS { close(stop); <-done; return peak }), nil
}
