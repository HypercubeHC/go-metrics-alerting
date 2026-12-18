package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
	"resty.dev/v3"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/middleware"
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

func testSugar() *zap.SugaredLogger {
	return zap.NewNop().Sugar()
}

func shortenRetryIntervals(t *testing.T) {
	t.Helper()
	original := retryIntervals
	retryIntervals = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryIntervals = original })
}

func dropConnection(w http.ResponseWriter) {
	serverConnection, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		serverConnection.Close()
	}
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

func createUnstableServer(failures int, backend *httptest.Server, attempts *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= int32(failures) {
			dropConnection(w)
			return
		}
		body, _ := io.ReadAll(r.Body)
		request, _ := http.NewRequest(r.Method, backend.URL, bytes.NewReader(body))
		request.Header = r.Header
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		defer response.Body.Close()
		w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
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
	require.NoError(t, sendBatch(context.Background(), server.URL, "", storages, s.client, testSugar()))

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

	require.NoError(t, sendBatch(context.Background(), server.URL, "", createStorages(), s.client, testSugar()))
	mx.Lock()
	defer mx.Unlock()
	assert.Equal(t, 0, requests)
}

func (s *SenderTestSuite) TestRetryablePostRetryTransportError() {
	t := s.T()
	shortenRetryIntervals(t)

	var attempts atomic.Int32
	droppingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		dropConnection(w)
	}))
	defer droppingServer.Close()

	batch := []model.Metric{{ID: "Alloc", MType: gauge, Value: new(float64)}}
	err := retryablePost(context.Background(), droppingServer.URL, "", batch, s.client, testSugar())
	require.Error(t, err)
	assert.Equal(t, int32(4), attempts.Load())
}

func (s *SenderTestSuite) TestRetryablePostNotRetryStatusError() {
	t := s.T()
	shortenRetryIntervals(t)

	var attempts atomic.Int32
	failingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failingServer.Close()

	batch := []model.Metric{{ID: "Alloc", MType: gauge, Value: new(float64)}}
	err := retryablePost(context.Background(), failingServer.URL, "", batch, s.client, testSugar())
	require.ErrorIs(t, err, errUnexpectedStatus)
	assert.Equal(t, int32(1), attempts.Load())
}

func (s *SenderTestSuite) TestRetryablePostContextCancel() {
	t := s.T()
	shortenRetryIntervals(t)

	var attempts atomic.Int32
	droppingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		dropConnection(w)
	}))
	defer droppingServer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	batch := []model.Metric{{ID: "Alloc", MType: gauge, Value: new(float64)}}
	err := retryablePost(ctx, droppingServer.URL, "", batch, s.client, testSugar())
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, int32(0), attempts.Load())
}

func (s *SenderTestSuite) TestCounterNotResetIfRequestFailed() {
	t := s.T()
	shortenRetryIntervals(t)

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		dropConnection(w)
	}))
	defer server.Close()

	storages := createStorages()
	storages[counter].Set("PollCount", storage.CounterToBytes(4))

	require.Error(t, sendBatch(context.Background(), server.URL, "", storages, s.client, testSugar()))
	assert.Equal(t, int32(4), requests.Load())
	counter, ok := storages[counter].Get("PollCount")
	assert.True(t, ok)
	assert.Equal(t, storage.Counter(4), storage.BytesToCounter(counter))
}

func (s *SenderTestSuite) TestSuccessRetryAfterServerRecovers() {
	t := s.T()
	shortenRetryIntervals(t)

	var attempts atomic.Int32
	var collected [][]model.Metric
	var contentType string
	var requests int
	var mx sync.Mutex

	testServer := createTestServer(&collected, &contentType, &requests, &mx)
	defer testServer.Close()

	unstableTestServer := createUnstableServer(2, testServer, &attempts)
	defer unstableTestServer.Close()

	storages := createStorages()
	storages[gauge].Set("Alloc", storage.GaugeToBytes(1.1))
	storages[counter].Set("PollCount", storage.CounterToBytes(5))

	require.NoError(t, sendBatch(context.Background(), unstableTestServer.URL, "", storages, s.client, testSugar()))
	assert.Equal(t, int32(3), attempts.Load())

	mx.Lock()
	require.Len(t, collected, 1)
	require.Len(t, collected[0], 2)
	assert.Equal(t, "Alloc", collected[0][0].ID)
	assert.Equal(t, "PollCount", collected[0][1].ID)
	mx.Unlock()

	gauge, ok := storages[gauge].Get("Alloc")
	require.True(t, ok)
	counter, ok := storages[counter].Get("PollCount")
	require.True(t, ok)
	assert.Equal(t, storage.Gauge(1.1), storage.BytesToGauge(gauge))
	assert.Equal(t, storage.Counter(0), storage.BytesToCounter(counter))
}

func (s *SenderTestSuite) TestSendBatchSetHashSHA256Header() {
	t := s.T()
	const key = "test-secret-key"

	var actualHash, expectedHash string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawBody, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		actualHash = r.Header.Get(middleware.HashSHA256Header)
		expectedHash = middleware.HashSHA256(rawBody, key)
		w.Header().Set("Content-Type", jsonTestHeader)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	storages := createStorages()
	storages[counter].Set("PollCount", storage.CounterToBytes(3))
	require.NoError(t, sendBatch(context.Background(), server.URL, key, storages, s.client, testSugar()))
	assert.NotEmpty(t, actualHash)
	assert.Equal(t, expectedHash, actualHash)

	require.NoError(t, sendBatch(context.Background(), server.URL, "", storages, s.client, testSugar()))
	assert.Empty(t, actualHash)
}

func (s *SenderTestSuite) TestSendMetricsLimitConcurrentRequests() {
	t := s.T()
	var active, maxActive atomic.Int32
	arrivals := make(chan struct{}, 2)
	responseGate := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := active.Add(1)
		for {
			peak := maxActive.Load()
			if current <= peak || maxActive.CompareAndSwap(peak, current) {
				break
			}
		}
		select {
		case arrivals <- struct{}{}:
		default:
		}
		<-responseGate
		active.Add(-1)
		w.Header().Set("Content-Type", jsonTestHeader)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	storages := createStorages()
	storages[gauge].Set("Alloc", storage.GaugeToBytes(1.2))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sendMetrics(ctx, server.URL, "", 2, time.Millisecond, s.client, storages, testSugar())
	}()

	for range 2 {
		select {
		case <-arrivals:
		case <-time.After(time.Second):
			t.Fatal("workers did not start concurrent requests")
		}
	}
	close(responseGate)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sendMetrics did not stop after context cancel")
	}
	assert.Equal(t, int32(2), maxActive.Load())
}

func (s *SenderTestSuite) TestSendMetricsStopWithContextCancel() {
	t := s.T()
	arrivals := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrivals <- struct{}{}:
		default:
		}
		w.Header().Set("Content-Type", jsonTestHeader)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	storages := createStorages()
	storages[gauge].Set("Alloc", storage.GaugeToBytes(0.8))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sendMetrics(ctx, server.URL, "", 1, time.Millisecond, s.client, storages, testSugar())
	}()

	select {
	case <-arrivals:
	case <-time.After(time.Second):
		t.Fatal("worker did not send request")
	}
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sendMetrics did not stop after context cancellation")
	}
}

func (s *SenderTestSuite) TestSendBatchConcurrentCountsPolls() {
	t := s.T()
	var requests atomic.Int32
	firstArrivals := make(chan struct{})
	secondArrivals := make(chan struct{})
	deltas := make(chan int64, 4)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reader, err := gzip.NewReader(r.Body)
		require.NoError(t, err)
		defer reader.Close()
		var batch []model.Metric
		require.NoError(t, json.NewDecoder(reader).Decode(&batch))
		for _, metric := range batch {
			if metric.ID == "PollCount" && metric.Delta != nil {
				deltas <- *metric.Delta
			}
		}
		if n := requests.Add(1); n == 1 {
			close(firstArrivals)
			<-secondArrivals
		} else if n == 2 {
			close(secondArrivals)
		}
		w.Header().Set("Content-Type", jsonTestHeader)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	storages := createStorages()
	storages[gauge].Set("Alloc", storage.GaugeToBytes(1.1))
	storages[counter].Set("PollCount", storage.CounterToBytes(7))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sendMetrics(ctx, server.URL, "", 2, 10*time.Millisecond, s.client, storages, testSugar())
	}()

	select {
	case <-firstArrivals:
	case <-time.After(time.Second):
		t.Fatal("first request not arrived")
	}
	for range 3 {
		getCounterMetrics(storages[counter])
	}

	var totalSent int64
	for range 2 {
		select {
		case delta := <-deltas:
			totalSent += delta
		case <-time.After(time.Second):
			t.Fatal("expected two PollCount deltas")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sendMetrics is not finished")
	}
	remaining, _ := storages[counter].Get("PollCount")
	t.Logf(
		"server deltas sum = %d, remaining PollCount = %d, actual polls = 10",
		totalSent, storage.BytesToCounter(remaining))
	assert.Equal(t, int64(10), totalSent)
}

func (s *SenderTestSuite) TestSendMetricsCancelRequestWithoutResponse() {
	t := s.T()
	s.client.SetTimeout(5 * time.Second)
	arrivals := make(chan struct{}, 1)

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)
		select {
		case arrivals <- struct{}{}:
		default:
		}
		<-request.Context().Done()
	}))
	defer server.Close()

	storages := createStorages()
	storages[gauge].Set("Alloc", storage.GaugeToBytes(1))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sendMetrics(ctx, server.URL, "", 1, time.Millisecond, s.client, storages, testSugar())
	}()

	select {
	case <-arrivals:
	case <-time.After(time.Second):
		t.Fatal("request not reached server")
	}
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("unanswered request is not canceled before client timeout")
	}
}
