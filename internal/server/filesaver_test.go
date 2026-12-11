package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/model"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

func testSugar() *zap.SugaredLogger {
	return zap.NewNop().Sugar()
}

func TestSaveMetricsNilSaver(t *testing.T) {
	assert.NotPanics(t, func() { SaveMetrics(nil, testSugar(), "test") })
}

func TestFileSaverMissingFile(t *testing.T) {
	testFilePath := filepath.Join(t.TempDir(), "no-such-file.json")
	gaugeStorage := storage.New[string, []byte]()
	counterStorage := storage.New[string, []byte]()

	assert.NoError(t, NewFileSaver(testFilePath, gaugeStorage, counterStorage).Load())
}

func TestFileSaverInvalidJSON(t *testing.T) {
	testFilePath := filepath.Join(t.TempDir(), "test.json")
	gaugeStorage := storage.New[string, []byte]()
	counterStorage := storage.New[string, []byte]()

	require.NoError(t, os.WriteFile(testFilePath, []byte("{test"), 0o644))
	assert.Error(t, NewFileSaver(testFilePath, gaugeStorage, counterStorage).Load())
}

func TestFileSaverSaveLoadData(t *testing.T) {
	testFilePath := filepath.Join(t.TempDir(), "metrics.json")
	gaugeStorage := storage.New[string, []byte]()
	restoredGaugeStorage := storage.New[string, []byte]()
	counterStorage := storage.New[string, []byte]()
	restoredCounterStorage := storage.New[string, []byte]()

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(2.01)))
	counterStorage.Set("PollCount", storage.CounterToBytes(storage.Counter(45)))

	require.NoError(t, NewFileSaver(testFilePath, gaugeStorage, counterStorage).Save())
	require.NoError(t, NewFileSaver(testFilePath, restoredGaugeStorage, restoredCounterStorage).Load())

	gaugeBytes, ok := restoredGaugeStorage.Get("Alloc")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(2.01), storage.BytesToGauge(gaugeBytes))

	counterBytes, ok := restoredCounterStorage.Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, storage.Counter(45), storage.BytesToCounter(counterBytes))
}

func TestFileSaverSavedData(t *testing.T) {
	testFilePath := filepath.Join(t.TempDir(), "metrics.json")
	gaugeStorage, counterStorage := storage.New[string, []byte](), storage.New[string, []byte]()
	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(0.2)))
	counterStorage.Set("PollCount", storage.CounterToBytes(storage.Counter(7)))

	require.NoError(t, NewFileSaver(testFilePath, gaugeStorage, counterStorage).Save())

	data, err := os.ReadFile(testFilePath)
	require.NoError(t, err)
	var metrics []model.Metric
	require.NoError(t, json.Unmarshal(data, &metrics))
	require.Len(t, metrics, 2)
	for _, metric := range metrics {
		switch metric.ID {
		case "Alloc":
			require.NotNil(t, metric.Value)
			assert.Equal(t, 0.2, *metric.Value)
		case "PollCount":
			require.NotNil(t, metric.Delta)
			assert.Equal(t, int64(7), *metric.Delta)
		default:
			t.Errorf("unknown metric %q", metric.ID)
		}
	}
}
