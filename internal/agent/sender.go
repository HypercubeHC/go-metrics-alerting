package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/middleware"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/model"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
	"resty.dev/v3"
)

var (
	jsonHeader          = "application/json"
	retryIntervals      = []time.Duration{time.Second, 3 * time.Second, 5 * time.Second}
	errUnexpectedStatus = errors.New("unexpected response from server")
)

func sendBatch(ctx context.Context, url, key string, storages map[string]*storage.MemStorage[string, []byte],
	client *resty.Client, sugar *zap.SugaredLogger) error {

	batch := collectMetrics(ctx, storages)
	if len(batch) == 0 {
		return nil
	}
	if err := retryablePost(ctx, url, key, batch, client, sugar); err != nil {
		return err
	}
	storages[counter].Set("PollCount", storage.CounterToBytes(storage.Counter(0)))
	return nil
}

func sendMetrics(ctx context.Context, url, key string,
	rateLimit int, timeInterval time.Duration, client *resty.Client,
	storages map[string]*storage.MemStorage[string, []byte], sugar *zap.SugaredLogger) {

	timer := time.NewTicker(timeInterval)
	defer timer.Stop()

	if !strings.HasPrefix(url, "http://") {
		url = "http://" + url
	}

	jobs := make(chan struct{}, rateLimit)
	var workers sync.WaitGroup
	for range rateLimit {
		workers.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-jobs:
					if err := sendBatch(ctx, url, key, storages, client, sugar); err != nil {
						sugar.Errorf("Failed to send metrics batch: %v", err)
					}
				}
			}
		})
	}
	defer func() {
		close(jobs)
		workers.Wait()
	}()

	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			select {
			case jobs <- struct{}{}:
			case <-ctx.Done():
				return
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

func postMetrics(url, key string, metrics []model.Metric, client *resty.Client) error {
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

	request := client.R().
		SetHeader("Content-Type", jsonHeader).
		SetHeader("Content-Encoding", "gzip").
		SetBody(compressed.Bytes())
	if key != "" {
		request.SetHeader(middleware.HashSHA256Header, middleware.HashSHA256(compressed.Bytes(), key))
	}
	response, err := request.Post(url + "/updates/")
	if err != nil {
		return err
	}
	if response.StatusCode() != http.StatusOK ||
		!strings.Contains(response.Header().Get("Content-Type"), jsonHeader) {
		return fmt.Errorf("%w: statusCode %d, content-type %q",
			errUnexpectedStatus, response.StatusCode(), response.Header().Get("Content-Type"))
	}
	_ = response.Body.Close()
	return nil
}

func isRetriablePostError(err error) bool {
	return err != nil && !errors.Is(err, errUnexpectedStatus)
}

func retryablePost(ctx context.Context, url, key string, batch []model.Metric, client *resty.Client, sugar *zap.SugaredLogger) error {
	err := postMetrics(url, key, batch, client)
	for attempt, interval := range retryIntervals {
		if !isRetriablePostError(err) {
			break
		}
		sugar.Warnf("Retriable send error, retry %d/%d in %s: %v", attempt+1, len(retryIntervals), interval, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
		err = postMetrics(url, key, batch, client)
	}
	return err
}
