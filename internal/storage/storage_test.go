package storage

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemStorage(t *testing.T) {
	memStorage := New[int, any]()

	tests := []struct {
		value any
	}{
		{
			value: true,
		},
		{
			value: false,
		},
		{
			value: -1,
		},
		{
			value: 0,
		},
		{
			value: 1,
		},
		{
			value: -0.9,
		},
		{
			value: 2.2,
		},
		{
			value: "",
		},
		{
			value: 't',
		},
		{
			value: "test",
		},
		{
			value: map[string]interface{}{
				"bool":   true,
				"zero":   0,
				"float":  0.122,
				"string": "123abctest",
			},
		},
		{
			value: []string{"test0", "test1", "test2", "test3"},
		},
	}

	for name, val := range tests {
		memStorage.Set(name, val.value)
	}

	keys := make([]int, 0)
	for name, val := range tests {
		keys = append(keys, name)
		valFromStorage, ok := memStorage.Get(name)
		require.True(t, ok)
		require.Equal(t, val.value, valFromStorage)
	}
	require.Equal(t, len(keys), memStorage.Size())
}

func TestMemStorageGaugeDelete(t *testing.T) {
	memStorage := New[string, Gauge]()
	memStorage.Set("gaugeTest", Gauge(1.1))
	memStorage.Delete("gaugeTest")

	_, ok := memStorage.Get("gaugeTest")
	assert.False(t, ok)
	assert.Equal(t, 0, memStorage.Size())
}

func TestMemStorageCounterDelete(t *testing.T) {
	memStorage := New[string, Counter]()
	memStorage.Set("counterTest", Counter(1))
	memStorage.Delete("counterTest")

	_, ok := memStorage.Get("counterTest")
	assert.False(t, ok)
	assert.Equal(t, 0, memStorage.Size())
}

func TestMemStorageKeys(t *testing.T) {
	memStorage := New[string, int]()
	memStorage.Set("test1", 1)
	memStorage.Set("test2", 2)

	assert.ElementsMatch(t, []string{"test1", "test2"}, memStorage.Keys())
	assert.Empty(t, New[string, int]().Keys())
}

func TestMemStorageCounterUpdate(t *testing.T) {
	memStorage := New[string, Counter]()
	memStorage.Set("PollCount", 1)
	memStorage.Update("PollCount", func(prev Counter) Counter { return prev + 2 })

	val, ok := memStorage.Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, Counter(3), val)
}

func TestMemStorageGaugeUpdate(t *testing.T) {
	memStorage := New[string, Gauge]()
	memStorage.Set("Alloc", 1.3)
	memStorage.Set("Alloc", 2.2)

	val, ok := memStorage.Get("Alloc")
	require.True(t, ok)
	assert.Equal(t, Gauge(2.2), val)
}

func TestMemStorageIter(t *testing.T) {
	memStorage := New[string, int]()
	testData := map[string]int{"test1": 1, "test2": 2, "test3": 3, "test4": 4}
	for name, val := range testData {
		memStorage.Set(name, val)
	}

	actualData := make(map[string]int)
	err := memStorage.Iter(context.Background(), func(name string, val int) error {
		actualData[name] = val
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, testData, actualData)
}

func TestMemStorageIterFnError(t *testing.T) {
	memStorage := New[string, int]()
	testData := map[string]int{"test1": 1, "test2": 2, "test3": 3, "test4": 4}
	for name, val := range testData {
		memStorage.Set(name, val)
	}

	testErr := errors.New("stop")
	calls := 0
	err := memStorage.Iter(context.Background(), func(name string, val int) error {
		calls++
		return testErr
	})
	assert.ErrorIs(t, err, testErr)
	assert.Equal(t, 1, calls)
}

func TestMemStorageIterCancelledContext(t *testing.T) {
	memStorage := New[string, int]()
	testData := map[string]int{"test1": 1, "test2": 2, "test3": 3, "test4": 4}
	for name, val := range testData {
		memStorage.Set(name, val)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := memStorage.Iter(ctx, func(name string, val int) error { return nil })
	assert.ErrorIs(t, err, context.Canceled)
}
