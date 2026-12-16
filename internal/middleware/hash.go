package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
)

const HashSHA256Header = "HashSHA256"

type hashResponseWriter struct {
	http.ResponseWriter
	body       bytes.Buffer
	statusCode int
}

func (rw *hashResponseWriter) WriteHeader(code int) {
	if rw.statusCode == 0 {
		rw.statusCode = code
	}
}

func (rw *hashResponseWriter) Write(data []byte) (int, error) {
	if rw.statusCode == 0 {
		rw.statusCode = http.StatusOK
	}
	return rw.body.Write(data)
}

func HashSHA256(data []byte, key string) string {
	hasher := hmac.New(sha256.New, []byte(key))
	_, _ = hasher.Write(data)
	return hex.EncodeToString(hasher.Sum(nil))
}

func HashMiddleware(key string) func(http.Handler) http.Handler {
	return func(handler http.Handler) http.Handler {
		if key == "" {
			return handler
		}
		return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
			body, err := io.ReadAll(request.Body)
			if err != nil {
				responseWriter.WriteHeader(http.StatusBadRequest)
				return
			}
			request.Body = io.NopCloser(bytes.NewReader(body))

			if provided := request.Header.Get(HashSHA256Header); provided != "" &&
				!hmac.Equal([]byte(HashSHA256(body, key)), []byte(provided)) {
				responseWriter.WriteHeader(http.StatusBadRequest)
				return
			}

			bufferedWriter := &hashResponseWriter{ResponseWriter: responseWriter}
			handler.ServeHTTP(bufferedWriter, request)
			if bufferedWriter.statusCode == 0 {
				bufferedWriter.statusCode = http.StatusOK
			}
			responseWriter.Header().Set(HashSHA256Header, HashSHA256(bufferedWriter.body.Bytes(), key))
			responseWriter.WriteHeader(bufferedWriter.statusCode)
			_, _ = responseWriter.Write(bufferedWriter.body.Bytes())
		})
	}
}
