package agent

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"resty.dev/v3"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/model"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

const jsonTestHeader = "application/json"

type SenderTestSuite struct {
	suite.Suite
	client *resty.Client
}

func TestSenderTestSuite(t *testing.T) {
	suite.Run(t, new(SenderTestSuite))
}

func (s *SenderTestSuite) SetupTest() {
	s.client = resty.New()
}

func createTestServer(collected *[][]model.Metric, contentType *string, requests *int, mx *sync.Mutex) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			compressReader, err := gzip.NewReader(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			defer compressReader.Close()
			body = compressReader
		}
		var batch []model.Metric
		if err := json.NewDecoder(body).Decode(&batch); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mx.Lock()
		*collected = append(*collected, batch)
		*contentType = r.Header.Get("Content-Type")
		*requests++
		mx.Unlock()
		w.Header().Set("Content-Type", jsonTestHeader)
		w.WriteHeader(http.StatusOK)
	}))
}

func (s *SenderTestSuite) TestSendBatchWithGaugeAndCounter() {
	t := s.T()
	var collected [][]model.Metric
	var contentType string
	var requests int
	var mx sync.Mutex
	server := createTestServer(&collected, &contentType, &requests, &mx)
	defer server.Close()

	storages := createStorages()
	storages[gauge].Set("Alloc", storage.GaugeToBytes(storage.Gauge(0.9)))
	storages[counter].Set("PollCount", storage.CounterToBytes(storage.Counter(7)))
	require.NoError(t, sendBatch(context.Background(), server.URL, storages, s.client))

	allocValue := float64(0.9)
	pollDelta := int64(7)
	expected := []model.Metric{
		{
			ID:    "Alloc",
			MType: gauge,
			Value: &allocValue,
		},
		{
			ID:    "PollCount",
			MType: counter,
			Delta: &pollDelta,
		},
	}

	mx.Lock()
	defer mx.Unlock()
	require.Equal(t, 1, requests)
	assert.ElementsMatch(t, expected, collected[0])
	assert.Equal(t, jsonTestHeader, contentType)

	gauge, ok := storages[gauge].Get("Alloc")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(0.9), storage.BytesToGauge(gauge))

	counter, ok := storages[counter].Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, storage.Counter(0), storage.BytesToCounter(counter))
}

func (s *SenderTestSuite) TestSendBatchWithEmptyBatch() {
	t := s.T()
	var collected [][]model.Metric
	var contentType string
	var requests int
	var mx sync.Mutex
	server := createTestServer(&collected, &contentType, &requests, &mx)
	defer server.Close()

	require.NoError(t, sendBatch(context.Background(), server.URL, createStorages(), s.client))
	mx.Lock()
	defer mx.Unlock()
	assert.Equal(t, 0, requests)
}

func (s *SenderTestSuite) TestCounterNotResetIfRequestFailed() {
	t := s.T()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	storages := createStorages()
	storages[counter].Set("PollCount", storage.CounterToBytes(4))

	require.Error(t, sendBatch(context.Background(), server.URL, storages, s.client))
	counter, ok := storages[counter].Get("PollCount")
	assert.True(t, ok)
	assert.Equal(t, storage.Counter(4), storage.BytesToCounter(counter))
}
