package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/handler"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/model"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/router"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

const testDefaultHeader = "text/plain; charset=utf-8"
const testJSONHeader = "application/json"

type HandlerTestSuite struct {
	suite.Suite
	router http.Handler
}

type fakePinger struct {
	err error
}

func TestMetricsTestSuite(t *testing.T) {
	suite.Run(t, new(HandlerTestSuite))
}

func (s *HandlerTestSuite) SetupTest() {
	s.router = router.NewRouter(storage.New[string, []byte](), storage.New[string, []byte](), nil)
}

func doRequest(t *testing.T, handler http.Handler, method, url string) *httptest.ResponseRecorder {
	t.Helper()
	request, err := http.NewRequest(method, url, nil)
	require.NoError(t, err)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func doJSONRequest(t *testing.T, handler http.Handler, method, url, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, url, strings.NewReader(body))
	request.Header.Set("Content-Type", testJSONHeader)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func (s *HandlerTestSuite) TestMetricsBatchUpdatePostHandlerGauge() {
	t := s.T()

	testBatch := `[{"id":"Alloc","type":"gauge","value":1.5},{"id":"PollCount","type":"counter","delta":3}]`
	testTestBatch := `[{"id":"Alloc","type":"gauge","value":3.5},{"id":"PollCount","type":"counter","delta":3}]`
	require.Equal(t, http.StatusOK, doJSONRequest(t, s.router, http.MethodPost, "/updates/", testBatch).Code)
	require.Equal(t, http.StatusOK, doJSONRequest(t, s.router, http.MethodPost, "/updates/", testTestBatch).Code)

	var gaugeMetric model.Metric
	recorderGauge := doJSONRequest(t, s.router, http.MethodPost, "/value", `{"id":"Alloc","type":"gauge"}`)
	require.Equal(t, http.StatusOK, recorderGauge.Code)
	require.NoError(t, json.Unmarshal(recorderGauge.Body.Bytes(), &gaugeMetric))
	require.NotNil(t, gaugeMetric.Value)
	assert.Equal(t, float64(3.5), *gaugeMetric.Value)
}

func (s *HandlerTestSuite) TestMetricsBatchUpdatePostHandlerCounter() {
	t := s.T()

	testBatch := `[{"id":"Alloc","type":"gauge","value":1.5},{"id":"PollCount","type":"counter","delta":3}]`
	testTestBatch := `[{"id":"Alloc","type":"gauge","value":3.5},{"id":"PollCount","type":"counter","delta":3}]`
	require.Equal(t, http.StatusOK, doJSONRequest(t, s.router, http.MethodPost, "/updates/", testBatch).Code)
	require.Equal(t, http.StatusOK, doJSONRequest(t, s.router, http.MethodPost, "/updates/", testTestBatch).Code)

	var counterMetric model.Metric
	recorderCounter := doJSONRequest(t, s.router, http.MethodPost, "/value", `{"id":"PollCount","type":"counter"}`)
	require.Equal(t, http.StatusOK, recorderCounter.Code)
	require.NoError(t, json.Unmarshal(recorderCounter.Body.Bytes(), &counterMetric))
	require.NotNil(t, counterMetric.Delta)
	assert.Equal(t, int64(6), *counterMetric.Delta)
}

func (s *HandlerTestSuite) TestMetricsBatchUpdatePostHandlerEmptyBatch() {
	t := s.T()
	assert.Equal(t, http.StatusOK, doJSONRequest(t, s.router, http.MethodPost, "/updates/", `[]`).Code)
}

func (s *HandlerTestSuite) TestMetricsBatchUpdatePostHandlerUnknowMetric() {
	t := s.T()
	assert.Equal(t, http.StatusNotFound, doJSONRequest(t, s.router, http.MethodPost, "/value", `{"id":"Sys","type":"gauge"}`).Code)
}

func (s *HandlerTestSuite) TestMetricsBatchUpdatePostHandlerInvalidBatches() {
	t := s.T()
	badBatches := []struct {
		name        string
		requestBody string
	}{
		{
			name:        "invalid json",
			requestBody: `[{"id":`,
		},
		{
			name:        "unknown type",
			requestBody: `[{"id":"Alloc","type":"test","value":1.5}]`,
		},
		{
			name:        "gauge without value",
			requestBody: `[{"id":"Alloc","type":"gauge"}]`,
		},
		{
			name:        "counter without delta",
			requestBody: `[{"id":"PollCount","type":"counter"}]`,
		},
		{
			name:        "empty id",
			requestBody: `[{"id":"","type":"gauge","value":1.5}]`,
		},
		{
			name:        "one bad metric invalidates whole batch",
			requestBody: `[{"id":"Sys","type":"gauge","value":1.5},{"id":"Alloc","type":"test"}]`,
		},
	}
	for _, test := range badBatches {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, http.StatusBadRequest, doJSONRequest(t, s.router, http.MethodPost, "/updates/", test.requestBody).Code)
		})
	}
}

func (s *HandlerTestSuite) TestValuePostHandler() {
	t := s.T()
	gaugePostStatusCode := doJSONRequest(t, s.router, http.MethodPost, "/update", `{"id":"Alloc","type":"gauge","value":1.5}`).Code
	counterPostStatusCode := doJSONRequest(t, s.router, http.MethodPost, "/update", `{"id":"PollCount","type":"counter","delta":7}`).Code
	require.Equal(t, http.StatusOK, gaugePostStatusCode)
	require.Equal(t, http.StatusOK, counterPostStatusCode)

	tests := []struct {
		name        string
		requestBody string
		statusCode  int
	}{
		{
			name:        "Gauge exists",
			requestBody: `{"id":"Alloc","type":"gauge"}`,
			statusCode:  http.StatusOK,
		},
		{
			name:        "Counter exists",
			requestBody: `{"id":"PollCount","type":"counter"}`,
			statusCode:  http.StatusOK,
		},
		{
			name:        "Gauge with correct value is OK",
			requestBody: `{"id":"Alloc","type":"gauge","value":0.8}`,
			statusCode:  http.StatusOK,
		},
		{
			name:        "Counter with correct value is OK",
			requestBody: `{"id":"PollCount","type":"counter","delta":1}`,
			statusCode:  http.StatusOK,
		},
		{
			name:        "Unknown metric",
			requestBody: `{"id":"Unknown","type":"gauge"}`,
			statusCode:  http.StatusNotFound,
		},
		{
			name:        "Unknown metric type",
			requestBody: `{"id":"Alloc","type":"test"}`,
			statusCode:  http.StatusBadRequest,
		},
		{
			name:        "Invalid json",
			requestBody: `{"id":`,
			statusCode:  http.StatusBadRequest,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actualCode := doJSONRequest(t, s.router, http.MethodPost, "/value", test.requestBody).Code
			assert.Equal(t, test.statusCode, actualCode)
		})
	}
}

func (s *HandlerTestSuite) TestValuePostHandlerReturnsGaugeValue() {
	t := s.T()
	var gaugeMetric model.Metric
	gaugePostStatusCode := doJSONRequest(t, s.router, http.MethodPost, "/update", `{"id":"Alloc","type":"gauge","value":0.6}`).Code
	require.Equal(t, http.StatusOK, gaugePostStatusCode)

	gaugePostResponse := doJSONRequest(t, s.router, http.MethodPost, "/value", `{"id":"Alloc","type":"gauge"}`)
	require.NoError(t, json.Unmarshal(gaugePostResponse.Body.Bytes(), &gaugeMetric))
	require.NotNil(t, gaugeMetric.Value)
	assert.Equal(t, 0.6, *gaugeMetric.Value)
}

func (s *HandlerTestSuite) TestValuePostHandlerReturnsCounterValue() {
	t := s.T()
	var counterMetric model.Metric
	counterPostStatusCode := doJSONRequest(t, s.router, http.MethodPost, "/update", `{"id":"PollCount","type":"counter","delta":2}`).Code
	require.Equal(t, http.StatusOK, counterPostStatusCode)

	counterResponse := doJSONRequest(t, s.router, http.MethodPost, "/value", `{"id":"PollCount","type":"counter"}`)
	require.NoError(t, json.Unmarshal(counterResponse.Body.Bytes(), &counterMetric))
	require.NotNil(t, counterMetric.Delta)
	assert.Equal(t, int64(2), *counterMetric.Delta)
}

func (s *HandlerTestSuite) TestUpdatePostHandler() {
	t := s.T()
	tests := []struct {
		name        string
		requestBody string
		statusCode  int
	}{
		{
			name:        "Gauge correct",
			requestBody: `{"id":"Alloc","type":"gauge","value":1.5}`,
			statusCode:  http.StatusOK,
		},
		{
			name:        "Counter correct",
			requestBody: `{"id":"PollCount","type":"counter","delta":2}`,
			statusCode:  http.StatusOK,
		},
		{
			name:        "Gauge without value",
			requestBody: `{"id":"Alloc","type":"gauge"}`,
			statusCode:  http.StatusBadRequest,
		},
		{
			name:        "Counter without delta",
			requestBody: `{"id":"PollCount","type":"counter"}`,
			statusCode:  http.StatusBadRequest,
		},
		{
			name:        "Unknown metric type",
			requestBody: `{"id":"test","type":"test","value":4}`,
			statusCode:  http.StatusBadRequest,
		},
		{
			name:        "Empty metric id",
			requestBody: `{"id":"","type":"gauge","value":1}`,
			statusCode:  http.StatusBadRequest,
		},
		{
			name:        "Empty metric type",
			requestBody: `{"id":"test","type":"","value":7}`,
			statusCode:  http.StatusBadRequest,
		},
		{
			name:        "Invalid json",
			requestBody: `{"id":`,
			statusCode:  http.StatusBadRequest,
		},
		{
			name:        "Empty body",
			requestBody: ``,
			statusCode:  http.StatusBadRequest,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actualCode := doJSONRequest(t, s.router, http.MethodPost, "/update", test.requestBody).Code
			assert.Equal(t, test.statusCode, actualCode)
		})
	}
}

func (s *HandlerTestSuite) TestUpdatePostHandlerCounterAccumulates() {
	t := s.T()
	var metric model.Metric
	testActualCode := doJSONRequest(t, s.router, http.MethodPost, "/update", `{"id":"PollCount","type":"counter","delta":2}`).Code
	require.Equal(t, http.StatusOK, testActualCode)

	response := doJSONRequest(t, s.router, http.MethodPost, "/update", `{"id":"PollCount","type":"counter","delta":3}`)

	require.Equal(t, http.StatusOK, response.Code)
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &metric))
	require.NotNil(t, metric.Delta)
	assert.Equal(t, int64(5), *metric.Delta)
}

func (s *HandlerTestSuite) TestGaugePostHandler() {
	t := s.T()
	tests := []struct {
		name       string
		url        string
		statusCode int
	}{
		{
			name:       "Gauge correct value",
			url:        "/update/gauge/test/0.8",
			statusCode: http.StatusOK,
		},
		{
			name:       "Gauge correct negative value",
			url:        "/update/gauge/test/-0.5",
			statusCode: http.StatusOK,
		},
		{
			name:       "Gauge incorrect value",
			url:        "/update/gauge/test/abc",
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "Gauge empty name",
			url:        "/update/gauge//0.8",
			statusCode: http.StatusNotFound,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := doRequest(t, s.router, http.MethodPost, test.url)
			assert.Equal(t, test.statusCode, response.Code)
			if test.statusCode == http.StatusOK {
				assert.Equal(t, testDefaultHeader, response.Header().Get("Content-Type"))
			}
		})
	}
}

func (s *HandlerTestSuite) TestGetGaugeHandlerNegative() {
	t := s.T()

	tests := []struct {
		name       string
		url        string
		statusCode int
	}{
		{
			name:       "Gauge unknown metric name",
			url:        "/update/gauge/unknown",
			statusCode: http.StatusNotFound,
		},
		{
			name:       "Gauge empty metric name",
			url:        "/update/gauge//",
			statusCode: http.StatusNotFound,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := doRequest(t, s.router, http.MethodGet, test.url)
			assert.Equal(t, test.statusCode, response.Code)
		})
	}
}

func (s *HandlerTestSuite) TestGaugeGetHandler() {
	t := s.T()

	tests := []struct {
		name       string
		postURL    string
		getURL     string
		value      storage.Gauge
		statusCode int
	}{
		{
			name:       "Gauge get metric \"Alloc\" is OK",
			postURL:    "/update/gauge/Alloc/0.8",
			getURL:     "/value/gauge/Alloc",
			value:      0.8,
			statusCode: http.StatusOK,
		},
		{
			name:       "Gauge get metric \"test\" is OK",
			postURL:    "/update/gauge/test/1.1",
			getURL:     "/value/gauge/test",
			value:      1.1,
			statusCode: http.StatusOK,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, http.StatusOK, doRequest(t, s.router, http.MethodPost, test.postURL).Code)
			response := doRequest(t, s.router, http.MethodGet, test.getURL)
			assert.Equal(t, test.statusCode, response.Code)
			assert.Equal(t, test.value.String(), response.Body.String())
			assert.Equal(t, testDefaultHeader, response.Header().Get("Content-Type"))
		})
	}
}

func (s *HandlerTestSuite) TestCounterPostHandler() {
	t := s.T()
	tests := []struct {
		name       string
		url        string
		statusCode int
	}{
		{
			name:       "Counter correct value",
			url:        "/update/counter/test/1",
			statusCode: http.StatusOK,
		},
		{
			name:       "Counter correct negative value",
			url:        "/update/counter/test/-1",
			statusCode: http.StatusOK,
		},
		{
			name:       "Counter incorrect value",
			url:        "/update/counter/test/abc",
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "Counter empty name",
			url:        "/update/counter//1",
			statusCode: http.StatusNotFound,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := doRequest(t, s.router, http.MethodPost, test.url)
			assert.Equal(t, test.statusCode, response.Code)
			if test.statusCode == http.StatusOK {
				assert.Equal(t, testDefaultHeader, response.Header().Get("Content-Type"))
			}
		})
	}
}

func (s *HandlerTestSuite) TestCounterPostHandlerAccumulates() {
	t := s.T()
	t.Run("Counter metric PollCounter sum 1 and 10 equal 11", func(t *testing.T) {
		require.Equal(t, http.StatusOK, doRequest(t, s.router, http.MethodPost, "/update/counter/PollCount/1").Code)
		require.Equal(t, http.StatusOK, doRequest(t, s.router, http.MethodPost, "/update/counter/PollCount/10").Code)

		response := doRequest(t, s.router, http.MethodGet, "/value/counter/PollCount")
		require.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "11", response.Body.String())
	})

}

func (s *HandlerTestSuite) TestGetCounterHandlerNegative() {
	t := s.T()

	tests := []struct {
		name       string
		url        string
		statusCode int
	}{
		{
			name:       "Counter unknown metric name",
			url:        "/update/counter/unknown",
			statusCode: http.StatusNotFound,
		},
		{
			name:       "Counter empty metric name",
			url:        "/update/counter//",
			statusCode: http.StatusNotFound,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := doRequest(t, s.router, http.MethodGet, test.url)
			assert.Equal(t, test.statusCode, response.Code)
		})
	}
}

func (s *HandlerTestSuite) TestCounterGetHandler() {
	t := s.T()

	tests := []struct {
		name       string
		postURL    string
		getURL     string
		value      storage.Counter
		statusCode int
	}{
		{
			name:       "Counter get metric \"PollCount\" is OK",
			postURL:    "/update/counter/PollCount/1",
			getURL:     "/value/counter/PollCount",
			value:      1,
			statusCode: http.StatusOK,
		},
		{
			name:       "Counter get metric \"Test\" is OK",
			postURL:    "/update/counter/Test/10",
			getURL:     "/value/counter/Test",
			value:      10,
			statusCode: http.StatusOK,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, http.StatusOK, doRequest(t, s.router, http.MethodPost, test.postURL).Code)
			response := doRequest(t, s.router, http.MethodGet, test.getURL)
			assert.Equal(t, test.statusCode, response.Code)
			assert.Equal(t, test.value.String(), response.Body.String())
			assert.Equal(t, testDefaultHeader, response.Header().Get("Content-Type"))
		})
	}
}

func (s *HandlerTestSuite) TestFailPostHandler() {
	t := s.T()
	tests := []struct {
		name       string
		url        string
		statusCode int
	}{
		{
			name:       "Post \"/\" - handler return Not Found status",
			url:        "/",
			statusCode: http.StatusNotFound,
		},
		{
			name:       "Post \"/update/\" - handler return bad request status",
			url:        "/update/",
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "Post \"/value/\" - handler return bad request status",
			url:        "/value/",
			statusCode: http.StatusBadRequest,
		},
	}
	for _, test := range tests {
		assert.Equal(t, test.statusCode, doRequest(t, s.router, http.MethodPost, test.url).Code)
	}
}

func (s *HandlerTestSuite) TestBadRequestPostHandler() {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	handler.BadRequestPostHandler()(recorder, request)
	assert.Equal(s.T(), http.StatusBadRequest, recorder.Code)
}

func (db fakePinger) PingContext(context.Context) error {
	return db.err
}

func (s *HandlerTestSuite) TestPingDatabaseGetHandler() {
	t := s.T()
	tests := []struct {
		name       string
		db         handler.Pinger
		statusCode int
	}{
		{
			name:       "Database connection is OK",
			db:         fakePinger{},
			statusCode: http.StatusOK,
		},
		{
			name:       "Database connection refused",
			db:         fakePinger{err: errors.New("connection refused")},
			statusCode: http.StatusInternalServerError,
		},
		{
			name:       "No database configured",
			db:         nil,
			statusCode: http.StatusInternalServerError,
		},
	}
	for _, test := range tests {
		s.Run(test.name, func() {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/ping", nil)
			handler.PingDatabaseGetHandler(test.db)(recorder, request)
			assert.Equal(t, test.statusCode, recorder.Code)
		})
	}
}
