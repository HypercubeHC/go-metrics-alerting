package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/model"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
	"resty.dev/v3"
)

var (
	jsonHeader     = "application/json"
	retryIntervals = []time.Duration{time.Second, 3 * time.Second, 5 * time.Second}
)

func sendBatch(ctx context.Context, url string, storages map[string]*storage.MemStorage[string, []byte], client *resty.Client) error {
	batch := collectMetrics(ctx, storages)
	if len(batch) == 0 {
		return nil
	}
	err := postMetrics(url, batch, client)
	for _, interval := range retryIntervals {
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
		err = postMetrics(url, batch, client)
	}
	if err != nil {
		return err
	}
	storages[counter].Set("PollCount", storage.CounterToBytes(storage.Counter(0)))
	return nil
}

func sendMetrics(ctx context.Context, url string, timeInterval time.Duration, client *resty.Client,
	storages map[string]*storage.MemStorage[string, []byte]) {

	timer := time.NewTicker(timeInterval)
	defer timer.Stop()

	if !strings.HasPrefix(url, "http://") {
		url = "http://" + url
	}

	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := sendBatch(ctx, url, storages, client); err != nil {
				fmt.Printf("Failed to send metrics batch; %s\n", err)
			}
		}
	}
}

func collectMetrics(ctx context.Context, storages map[string]*storage.MemStorage[string, []byte]) []model.Metric {
	var batch []model.Metric
	_ = storages[gauge].Iter(ctx, func(name string, val []byte) error {
		value := float64(storage.BytesToGauge(val))
		batch = append(batch, model.Metric{ID: name, MType: gauge, Value: &value})
		return nil
	})
	_ = storages[counter].Iter(ctx, func(name string, val []byte) error {
		delta := int64(storage.BytesToCounter(val))
		batch = append(batch, model.Metric{ID: name, MType: counter, Delta: &delta})
		return nil
	})
	return batch
}

func postMetrics(url string, metrics []model.Metric, client *resty.Client) error {
	body, err := json.Marshal(metrics)
	if err != nil {
		return err
	}

	var compressed bytes.Buffer
	compressWriter := gzip.NewWriter(&compressed)
	if _, err := compressWriter.Write(body); err != nil {
		return err
	}
	if err := compressWriter.Close(); err != nil {
		return err
	}

	response, err := client.R().
		SetHeader("Content-Type", jsonHeader).
		SetHeader("Content-Encoding", "gzip").
		SetBody(compressed.Bytes()).
		Post(url + "/updates/")
	if err != nil {
		return err
	}
	if response.StatusCode() != http.StatusOK ||
		!strings.Contains(response.Header().Get("Content-Type"), jsonHeader) {
		return fmt.Errorf("failed to send metrics batch. statusCode %d, content-type %q",
			response.StatusCode(), response.Header().Get("Content-Type"))
	}
	return response.Body.Close()
}
