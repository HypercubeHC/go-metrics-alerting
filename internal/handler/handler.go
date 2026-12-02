package handler

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/model"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

const (
	CounterType = "counter"
	GaugeType   = "gauge"
)

var (
	defaultHeader = "text/plain; charset=utf-8"
	htmlHeader    = "text/html; charset=utf-8"
	jsonHeader    = "application/json"
	pingTimeout   = 5
)

type Repository interface {
	Get(name string) ([]byte, bool)
	Set(name string, val []byte)
	Update(name string, fn func(prev []byte) []byte)
	Keys() []string
	Iter(ctx context.Context, fn func(name string, val []byte) error) error
	Size() int
	Delete(name string)
}

type Pinger interface {
	PingContext(ctx context.Context) error
}

// all metrics on "ADDRESS:PORT/"

func GetAllMetricsHandler(gaugeStorage Repository, counterStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		responseWriter.Header().Set("Content-Type", htmlHeader)
		responseWriter.WriteHeader(http.StatusOK)
		page := GetMainPage(gaugeStorage, counterStorage)
		_, _ = io.WriteString(responseWriter, page)
	}
}

func ValuePostHandler(gaugeStorage Repository, counterStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		var metric model.Metric
		responseWriter.Header().Set("Content-Type", jsonHeader)

		badRequestStatus := checkIfBadRequest(request, responseWriter, &metric)
		if badRequestStatus {
			return
		}

		switch metric.MType {
		case GaugeType:
			val, ok := gaugeStorage.Get(metric.ID)
			if !ok {
				responseWriter.WriteHeader(http.StatusNotFound)
				return
			}
			value := float64(storage.BytesToGauge(val))
			metric.Value = &value
		case CounterType:
			val, ok := counterStorage.Get(metric.ID)
			if !ok {
				responseWriter.WriteHeader(http.StatusNotFound)
				return
			}
			delta := int64(storage.BytesToCounter(val))
			metric.Delta = &delta
		default:
			responseWriter.WriteHeader(http.StatusBadRequest)
			return
		}

		responseWriter.WriteHeader(http.StatusOK)
		json.NewEncoder(responseWriter).Encode(metric)
	}
}

func UpdatePostHandler(gaugeStorage Repository, counterStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		responseWriter.Header().Set("Content-Type", jsonHeader)

		var metric model.Metric
		badRequestStatus := checkIfBadRequest(request, responseWriter, &metric)
		if badRequestStatus {
			return
		}

		switch metric.MType {
		case GaugeType:
			if metric.ID == "" || metric.Value == nil {
				responseWriter.WriteHeader(http.StatusBadRequest)
				return
			}
			gaugeStorage.Set(metric.ID, storage.GaugeToBytes(storage.Gauge(*metric.Value)))
		case CounterType:
			if metric.ID == "" || metric.Delta == nil {
				responseWriter.WriteHeader(http.StatusBadRequest)
				return
			}
			sum, overflow := addCounter(counterStorage, metric.ID, storage.Counter(*metric.Delta))
			if overflow {
				responseWriter.WriteHeader(http.StatusBadRequest)
				return
			}
			sumInt := int64(sum)
			metric.Delta = &sumInt
		default:
			responseWriter.WriteHeader(http.StatusBadRequest)
			return
		}

		responseWriter.WriteHeader(http.StatusOK)
		json.NewEncoder(responseWriter).Encode(metric)
	}
}

func MetricsBatchUpdatePostHandler(gaugeStorage Repository, counterStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		responseWriter.Header().Set("Content-Type", jsonHeader)

		if request.Body == nil {
			responseWriter.WriteHeader(http.StatusBadRequest)
			return
		}
		var metrics []model.Metric
		if err := json.NewDecoder(request.Body).Decode(&metrics); err != nil {
			responseWriter.WriteHeader(http.StatusBadRequest)
			return
		}

		for _, metric := range metrics {
			valid := metric.ID != "" &&
				(metric.MType == GaugeType && metric.Value != nil ||
					metric.MType == CounterType && metric.Delta != nil)
			if !valid {
				responseWriter.WriteHeader(http.StatusBadRequest)
				return
			}
		}

		for i, metric := range metrics {
			switch metric.MType {
			case GaugeType:
				gaugeStorage.Set(metric.ID, storage.GaugeToBytes(storage.Gauge(*metric.Value)))
			case CounterType:
				sum, overflow := addCounter(counterStorage, metric.ID, storage.Counter(*metric.Delta))
				if overflow {
					responseWriter.WriteHeader(http.StatusBadRequest)
					return
				}
				sumInt := int64(sum)
				metrics[i].Delta = &sumInt
			}
		}

		responseWriter.WriteHeader(http.StatusOK)
		json.NewEncoder(responseWriter).Encode(metrics)
	}
}

// gauge handlers

func GaugePostHandler(gaugeStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		responseWriter.Header().Set("Content-Type", defaultHeader)
		name := getName(request)
		if len(name) == 0 {
			responseWriter.WriteHeader(http.StatusNotFound)
			return
		}

		valueFloat, err := storage.ParseGauge(chi.URLParam(request, "value"))
		if err != nil {
			responseWriter.WriteHeader(http.StatusBadRequest)
			return
		}
		gaugeStorage.Set(name, storage.GaugeToBytes(valueFloat))
		responseWriter.WriteHeader(http.StatusOK)
	}
}

func GaugeGetHandler(gaugeStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		name := getName(request)
		if len(name) == 0 {
			responseWriter.WriteHeader(http.StatusNotFound)
			return
		}

		if gaugeValue, ok := gaugeStorage.Get(name); ok {
			gaugeValueStr := storage.BytesToGauge(gaugeValue).String()
			responseWriter.Header().Set("Content-Type", defaultHeader)
			responseWriter.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(responseWriter, gaugeValueStr)
			return
		}
		responseWriter.WriteHeader(http.StatusNotFound)
	}
}

// counter handlers

func CounterPostHandler(counterStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		responseWriter.Header().Set("Content-Type", defaultHeader)
		name := getName(request)
		if len(name) == 0 {
			responseWriter.WriteHeader(http.StatusNotFound)
			return
		}

		valueInt, err := storage.ParseCounter(chi.URLParam(request, "value"))
		if err != nil {
			responseWriter.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, overflow := addCounter(counterStorage, name, valueInt); overflow {
			responseWriter.WriteHeader(http.StatusBadRequest)
			return
		}
		responseWriter.WriteHeader(http.StatusOK)
	}
}

func CounterGetHandler(counterStorage Repository) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		name := getName(request)
		if len(name) == 0 {
			responseWriter.WriteHeader(http.StatusNotFound)
			return
		}

		if counterValue, ok := counterStorage.Get(name); ok {
			counterValueStr := storage.BytesToCounter(counterValue).String()
			responseWriter.Header().Set("Content-Type", defaultHeader)
			responseWriter.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(responseWriter, counterValueStr)
			return
		}
		responseWriter.WriteHeader(http.StatusNotFound)
	}
}

// another handlers (e.g. for fails)

func FailPostHandler() func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		responseWriter.Header().Set("Content-Type", defaultHeader)
		name := getName(request)
		if len(name) == 0 {
			responseWriter.WriteHeader(http.StatusNotFound)
			return
		}
		responseWriter.WriteHeader(http.StatusBadRequest)
	}
}

func BadRequestPostHandler() func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		responseWriter.Header().Set("Content-Type", defaultHeader)
		responseWriter.WriteHeader(http.StatusBadRequest)
	}
}

func PingDatabaseGetHandler(db Pinger) func(http.ResponseWriter, *http.Request) {
	return func(responseWriter http.ResponseWriter, request *http.Request) {
		if db == nil {
			responseWriter.WriteHeader(http.StatusInternalServerError)
			return
		}
		ctx, cancel := context.WithTimeout(request.Context(), time.Duration(pingTimeout)*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			responseWriter.WriteHeader(http.StatusInternalServerError)
			return
		}
		responseWriter.WriteHeader(http.StatusOK)
	}
}

func getName(request *http.Request) string {
	return chi.URLParam(request, "name")
}

func checkIfBadRequest(request *http.Request, responseWriter http.ResponseWriter, metric *model.Metric) bool {
	if request.Body == nil {
		responseWriter.WriteHeader(http.StatusBadRequest)
		return true
	}
	if err := json.NewDecoder(request.Body).Decode(&metric); err != nil {
		responseWriter.WriteHeader(http.StatusBadRequest)
		return true
	}
	return false
}

func addCounter(counterStorage Repository, name string, counterIncrement storage.Counter) (storage.Counter, bool) {
	var counter storage.Counter
	var overflow bool
	counterStorage.Update(name, func(prev []byte) []byte {
		var prevCounter storage.Counter
		if len(prev) == 8 {
			prevCounter = storage.BytesToCounter(prev)
		}
		if (prevCounter > 0 && counterIncrement > math.MaxInt64-prevCounter) || (prevCounter < 0 && counterIncrement < math.MinInt64-prevCounter) {
			overflow = true
			return prev
		}
		counter = prevCounter + counterIncrement
		return storage.CounterToBytes(counter)
	})
	return counter, overflow
}
