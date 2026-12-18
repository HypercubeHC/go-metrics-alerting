package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
	"go.uber.org/zap"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

func getSystemMetrics(ctx context.Context, timeInterval time.Duration,
	gaugeStorage *storage.MemStorage[string, []byte], sugar *zap.SugaredLogger) {

	timer := time.NewTicker(timeInterval)
	defer timer.Stop()

	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			collectSystemMetrics(gaugeStorage, sugar)
		}
	}
}

func collectSystemMetrics(gaugeStorage *storage.MemStorage[string, []byte], sugar *zap.SugaredLogger) {
	if memStats, err := mem.VirtualMemory(); err != nil {
		sugar.Warnf("Failed to collect memory stats: %v", err)
	} else {
		gaugeStorage.Set("TotalMemory", storage.GaugeToBytes(storage.Gauge(memStats.Total)))
		gaugeStorage.Set("FreeMemory", storage.GaugeToBytes(storage.Gauge(memStats.Free)))
	}

	if cpuUsages, err := cpu.Percent(0, true); err != nil {
		sugar.Warnf("Failed to collect CPU stats: %v", err)
	} else {
		for i, usage := range cpuUsages {
			gaugeStorage.Set(fmt.Sprintf("CPUutilization%d", i+1), storage.GaugeToBytes(storage.Gauge(usage)))
		}
	}
}
