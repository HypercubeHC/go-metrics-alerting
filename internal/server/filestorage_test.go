package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/config"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/model"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

func TestSetupStoragesWithoutFile(t *testing.T) {
	testConfig := &config.ServerConfig{FileStoragePath: ""}
	gaugeStorage, counterStorage, saver := SetupStorages(testConfig, testSugar(), nil)

	assert.Nil(t, saver)
	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(0.3)))
	counterStorage.Set("PollCount", storage.CounterToBytes(storage.Counter(2)))
	assert.Equal(t, 1, gaugeStorage.Size())
	assert.Equal(t, 1, counterStorage.Size())
}

func TestFileStorageCallsOnWrite(t *testing.T) {
	calls := 0
	fileStorage := NewFileStorage(storage.New[string, []byte](), func() { calls++ })

	fileStorage.Set("gauge", storage.GaugeToBytes(storage.Gauge(0.2)))
	assert.Equal(t, 1, calls)

	fileStorage.Update("counter", func(prev []byte) []byte { return storage.CounterToBytes(storage.Counter(1)) })
	assert.Equal(t, 2, calls)

	_, _ = fileStorage.Get("gauge")
	assert.Equal(t, 2, calls)
}

func TestSetupStoragesRestoreAndSyncSave(t *testing.T) {
	var metrics []model.Metric
	testFilePath := filepath.Join(t.TempDir(), "metrics.json")
	gaugeStorage := storage.New[string, []byte]()
	counterStorage := storage.New[string, []byte]()
	testConfig := &config.ServerConfig{
		FileStoragePath: testFilePath,
		Restore:         true,
		StoreInterval:   0,
	}

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(2.21)))
	require.NoError(t, NewFileSaver(testFilePath, gaugeStorage, counterStorage).Save())

	gaugeRestoredStorage, counterRestoredStorage, saver := SetupStorages(testConfig, testSugar(), nil)
	require.NotNil(t, saver)

	gaugeBytes, ok := gaugeRestoredStorage.Get("Alloc")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(2.21), storage.BytesToGauge(gaugeBytes))

	counterRestoredStorage.Update("PollCount", func(prev []byte) []byte { return storage.CounterToBytes(storage.Counter(11)) })

	testData, err := os.ReadFile(testFilePath)
	require.NoError(t, err)

	require.NoError(t, json.Unmarshal(testData, &metrics))
	foundValue := false
	for _, metric := range metrics {
		if metric.ID == "PollCount" && metric.Delta != nil && *metric.Delta == 11 {
			foundValue = true
		} else if metric.ID == "Alloc" && metric.Value != nil && *metric.Value == 2.21 {
			foundValue = true
		}
	}
	assert.True(t, foundValue)
}
