package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	defaultJSONHeader = "application/json"
	defaultTextHeader = "text/plain; charset=utf-8"
	gzipTestHeader    = "gzip"
)

func gzipBytes(t *testing.T, data string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	_, err := writer.Write([]byte(data))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return buf.Bytes()
}

func TestCompressMiddlewareDecompressesRequestBody(t *testing.T) {
	var receivedBody string
	testHandler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		receivedBody = string(body)
	})

	request := httptest.NewRequest(http.MethodPost, "/update", bytes.NewReader(gzipBytes(t, `{"id":"Alloc"}`)))
	request.Header.Set("Content-Encoding", gzipTestHeader)
	CompressMiddleware(testHandler).ServeHTTP(httptest.NewRecorder(), request)

	assert.Equal(t, `{"id":"Alloc"}`, receivedBody)
}

func TestCompressMiddlewareCompressesResponse(t *testing.T) {
	testHandler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", defaultJSONHeader)
		_, _ = rw.Write([]byte(`{"id":"Alloc"}`))
	})

	request := httptest.NewRequest(http.MethodPost, "/value", nil)
	request.Header.Set("Accept-Encoding", gzipTestHeader)
	recorder := httptest.NewRecorder()
	CompressMiddleware(testHandler).ServeHTTP(recorder, request)

	assert.Equal(t, gzipTestHeader, recorder.Header().Get("Content-Encoding"))
	reader, err := gzip.NewReader(recorder.Body)
	require.NoError(t, err)
	recievedBody, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, `{"id":"Alloc"}`, string(recievedBody))
}

func TestCompressMiddlewareSkipPlainTextResponse(t *testing.T) {
	testHandler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", defaultTextHeader)
		_, _ = rw.Write([]byte("1.1"))
	})

	request := httptest.NewRequest(http.MethodGet, "/value/gauge/Alloc", nil)
	request.Header.Set("Accept-Encoding", gzipTestHeader)
	recorder := httptest.NewRecorder()
	CompressMiddleware(testHandler).ServeHTTP(recorder, request)

	assert.Empty(t, recorder.Header().Get("Content-Encoding"))
	assert.Equal(t, "1.1", recorder.Body.String())
}

func TestCompressMiddlewareWithoutAcceptEncoding(t *testing.T) {
	testHeader := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_, _ = rw.Write([]byte(`{"id":"Alloc"}`))
	})

	request := httptest.NewRequest(http.MethodPost, "/value", nil)
	recorder := httptest.NewRecorder()
	CompressMiddleware(testHeader).ServeHTTP(recorder, request)

	assert.Empty(t, recorder.Header().Get("Content-Encoding"))
	assert.Equal(t, `{"id":"Alloc"}`, recorder.Body.String())
}

func TestCompressMiddlewareInvalidGzip(t *testing.T) {
	testHandler := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		t.Error("invalid gzip")
	})

	request := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader("test"))
	request.Header.Set("Content-Encoding", gzipTestHeader)
	recorder := httptest.NewRecorder()
	CompressMiddleware(testHandler).ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusBadRequest, recorder.Code)
}
