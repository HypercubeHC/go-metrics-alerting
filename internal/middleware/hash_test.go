package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashMiddleware(t *testing.T) {
	const testKey = "test-secret-key"
	const requestBody = `[{"id":"PollCount","type":"counter","delta":5}]`
	const responseBody = `{"id":"PollCount","type":"counter","delta":10}`
	handler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Equal(t, requestBody, string(body))
		rw.Header().Set("Content-Type", defaultJSONHeader)
		rw.WriteHeader(http.StatusOK)
		_, _ = rw.Write([]byte(responseBody))
	})

	tests := []struct {
		name       string
		headerHash string
		wantStatus int
		wantCalled bool
	}{
		{
			name:       "Valid hash",
			headerHash: HashSHA256([]byte(requestBody), testKey),
			wantStatus: http.StatusOK,
			wantCalled: true,
		},
		{
			name:       "Invalid hash",
			headerHash: HashSHA256([]byte(requestBody), "test-invalid-key"),
			wantStatus: http.StatusBadRequest,
			wantCalled: false,
		},
		{
			name:       "Missing hash skips verification",
			wantStatus: http.StatusOK,
			wantCalled: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			called := false
			handler := http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
				called = true
				handler.ServeHTTP(responseWriter, request)
			})
			request := httptest.NewRequest(http.MethodPost, "/updates/", bytes.NewBufferString(requestBody))
			if test.headerHash != "" {
				request.Header.Set(HashSHA256Header, test.headerHash)
			}
			recorder := httptest.NewRecorder()
			HashMiddleware(testKey)(handler).ServeHTTP(recorder, request)
			assert.Equal(t, test.wantStatus, recorder.Code)
			assert.Equal(t, test.wantCalled, called)
			if test.wantCalled {
				assert.Equal(t, responseBody, recorder.Body.String())
				assert.Equal(t, HashSHA256([]byte(responseBody), testKey), recorder.Header().Get(HashSHA256Header))
			} else {
				assert.Empty(t, recorder.Header().Get(HashSHA256Header))
			}
		})
	}
}

func TestHashMiddlewareWithCompression(t *testing.T) {
	const testKey = "test-secret-key"
	const requestBody = `[{"id":"Alloc","type":"gauge","value":0.8}]`
	var receivedBody string
	compressedRequest := gzipBytes(t, requestBody)
	handler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		receivedBody = string(body)
		rw.Header().Set("Content-Type", defaultJSONHeader)
		_, _ = rw.Write([]byte(requestBody))
	})
	hashHandler := HashMiddleware(testKey)(CompressMiddleware(handler))
	request := httptest.NewRequest(http.MethodPost, "/updates/", bytes.NewReader(compressedRequest))
	request.Header.Set("Content-Encoding", gzipTestHeader)
	request.Header.Set("Accept-Encoding", gzipTestHeader)
	request.Header.Set(HashSHA256Header, HashSHA256(compressedRequest, testKey))
	recorder := httptest.NewRecorder()
	hashHandler.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, requestBody, receivedBody)

	compressedResponse := recorder.Body.Bytes()
	reader, err := gzip.NewReader(bytes.NewReader(compressedResponse))
	require.NoError(t, err)
	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, requestBody, string(decompressed))
	assert.Equal(t, HashSHA256(compressedResponse, testKey), recorder.Header().Get(HashSHA256Header))
}

func TestHashMiddlewareDisabledWithoutKey(t *testing.T) {
	called := false
	handler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		called = true
		rw.WriteHeader(http.StatusOK)
	})
	recorder := httptest.NewRecorder()
	HashMiddleware("")(handler).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/updates/", nil))

	assert.True(t, called)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Empty(t, recorder.Header().Get(HashSHA256Header))
}
