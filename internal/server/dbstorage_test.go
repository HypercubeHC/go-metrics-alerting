package server

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/handler"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

func setupPostgresStorages(t *testing.T, names ...string) (gauge, counter *PostgresStorage) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("SKIP: TEST_DATABASE_DSN is empty")
	}

	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	require.NoError(t, RunMigrations(db))

	gauge = NewPostgresStorage(db, handler.GaugeType, testSugar())
	counter = NewPostgresStorage(db, handler.CounterType, testSugar())
	for _, name := range names {
		gauge.Delete(name)
		counter.Delete(name)
	}
	return gauge, counter
}

func TestPostgresStorageGetGauge(t *testing.T) {
	gaugeStorage, _ := setupPostgresStorages(t, "Alloc", "test")

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(1.1)))
	val, ok := gaugeStorage.Get("Alloc")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(1.1), storage.BytesToGauge(val))

	_, ok = gaugeStorage.Get("test")
	assert.False(t, ok)
}

func TestPostgresStorageGetCounter(t *testing.T) {
	_, counterStorage := setupPostgresStorages(t, "test", "Counter")

	counterStorage.Set("PollCount", storage.CounterToBytes(storage.Counter(1)))
	val, ok := counterStorage.Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, storage.Counter(1), storage.BytesToCounter(val))

	_, ok = counterStorage.Get("test")
	assert.False(t, ok)
}

func TestPostgresStorageSetGauge(t *testing.T) {
	gaugeStorage, _ := setupPostgresStorages(t, "Alloc", "test")

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(0.1)))
	val, ok := gaugeStorage.Get("Alloc")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(0.1), storage.BytesToGauge(val))

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(1.4)))
	val, ok = gaugeStorage.Get("Alloc")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(1.4), storage.BytesToGauge(val))
}

func TestPostgresStorageUpdateCounter(t *testing.T) {
	_, counterStorage := setupPostgresStorages(t, "PollCount")

	counterStorage.Update("PollCount", func(prev []byte) []byte {
		var counter storage.Counter
		if prev != nil {
			counter = storage.BytesToCounter(prev)
		}
		return storage.CounterToBytes(counter + 1)
	})
	counterStorage.Update("PollCount", func(prev []byte) []byte {
		return storage.CounterToBytes(storage.BytesToCounter(prev) + 2)
	})
	val, ok := counterStorage.Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, storage.Counter(3), storage.BytesToCounter(val))
}

func TestPostgresStorageSameMetricNames(t *testing.T) {
	gaugeStorage, counterStorage := setupPostgresStorages(t, "PollCount")

	counterStorage.Update("PollCount", func(prev []byte) []byte {
		return storage.CounterToBytes(storage.Counter(3))
	})
	gaugeStorage.Set("PollCount", storage.GaugeToBytes(storage.Gauge(0.3)))

	val, ok := gaugeStorage.Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(0.3), storage.BytesToGauge(val))
	val, ok = counterStorage.Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, storage.Counter(3), storage.BytesToCounter(val))
}

func TestPostgresStorageKeysSize(t *testing.T) {
	gaugeStorage, _ := setupPostgresStorages(t, "Alloc", "Sys")
	sizeBefore := gaugeStorage.Size()

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(1.1)))
	gaugeStorage.Set("Sys", storage.GaugeToBytes(storage.Gauge(2.3)))

	assert.Contains(t, gaugeStorage.Keys(), "Alloc")
	assert.Contains(t, gaugeStorage.Keys(), "Sys")
	assert.Equal(t, sizeBefore+2, gaugeStorage.Size())
}

func TestPostgresStorageIter(t *testing.T) {
	gaugeStorage, _ := setupPostgresStorages(t, "Alloc")

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(1.5)))

	collected := map[string][]byte{}
	require.NoError(t, gaugeStorage.Iter(context.Background(), func(name string, val []byte) error {
		collected[name] = val
		return nil
	}))
	assert.Contains(t, collected, "Alloc")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assert.ErrorIs(t, gaugeStorage.Iter(ctx, func(name string, val []byte) error { return nil }), context.Canceled)
}

func TestPostgresStorageDelete(t *testing.T) {
	gaugeStorage, _ := setupPostgresStorages(t, "Alloc")

	gaugeStorage.Set("Alloc", storage.GaugeToBytes(storage.Gauge(6.3)))
	gaugeStorage.Delete("Alloc")

	_, ok := gaugeStorage.Get("Alloc")
	assert.False(t, ok)
}
