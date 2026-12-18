package agent

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

type SystemMetricsTestSuite struct {
	suite.Suite
	gaugeStorage *storage.MemStorage[string, []byte]
}

func TestSystemMetricsTestSuite(t *testing.T) {
	suite.Run(t, new(SystemMetricsTestSuite))
}

func (s *SystemMetricsTestSuite) SetupTest() {
	s.gaugeStorage = createStorages()[gauge]
	collectSystemMetrics(s.gaugeStorage, testSugar())
}

func (s *SystemMetricsTestSuite) TestTotalMemory() {
	t := s.T()
	totalMemoryVal, ok := s.gaugeStorage.Get("TotalMemory")
	require.True(t, ok)
	assert.Positive(t, storage.BytesToGauge(totalMemoryVal))
}

func (s *SystemMetricsTestSuite) TestFreeMemory() {
	t := s.T()
	freeMemoryVal, ok := s.gaugeStorage.Get("FreeMemory")
	require.True(t, ok)
	assert.GreaterOrEqual(t, storage.BytesToGauge(freeMemoryVal), storage.Gauge(0))
}

func (s *SystemMetricsTestSuite) TestCPUUtilization() {
	t := s.T()
	for i := 1; i <= runtime.NumCPU(); i++ {
		usage, ok := s.gaugeStorage.Get(fmt.Sprintf("CPUutilization%d", i))
		require.True(t, ok)
		value := storage.BytesToGauge(usage)
		assert.GreaterOrEqual(t, value, storage.Gauge(0))
		assert.LessOrEqual(t, value, storage.Gauge(100))
	}
}
