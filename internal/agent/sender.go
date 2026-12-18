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

type batchJob struct {
	metrics   []model.Metric
	pollCount storage.Counter
}

func sendBatch(ctx context.Context, url, key string, storages map[string]*storage.MemStorage[string, []byte],
	client *resty.Client, sugar *zap.SugaredLogger) error {

	batch, pollCount := collectMetrics(ctx, storages)
	if len(batch) == 0 {
		return nil
	}
	if err := retryablePost(ctx, url, key, batch, client, sugar); err != nil {
		restorePollCount(storages[counter], pollCount)
		return err
	}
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

	jobs := make(chan batchJob, rateLimit)
	var workers sync.WaitGroup
	for range rateLimit {
		workers.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case job := <-jobs:
					if err := retryablePost(ctx, url, key, job.metrics, client, sugar); err != nil {
						restorePollCount(storages[counter], job.pollCount)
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
			batch, pollCount := collectMetrics(ctx, storages)
			if len(batch) == 0 {
				continue
			}
			select {
			case jobs <- batchJob{metrics: batch, pollCount: pollCount}:
			case <-ctx.Done():
				restorePollCount(storages[counter], pollCount)
				return
			}
		}
	}
}

func collectMetrics(ctx context.Context, storages map[string]*storage.MemStorage[string, []byte]) ([]model.Metric, storage.Counter) {
	var batch []model.Metric
	_ = storages[gauge].Iter(ctx, func(name string, val []byte) error {
		value := float64(storage.BytesToGauge(val))
		batch = append(batch, model.Metric{ID: name, MType: gauge, Value: &value})
		return nil
	})

	var pollCount storage.Counter
	if _, ok := storages[counter].Get("PollCount"); ok {
		storages[counter].Update("PollCount", func(prev []byte) []byte {
			pollCount = storage.BytesToCounter(prev)
			return storage.CounterToBytes(0)
		})
		delta := int64(pollCount)
		batch = append(batch, model.Metric{ID: "PollCount", MType: counter, Delta: &delta})
	}
	return batch, pollCount
}

func postMetrics(ctx context.Context, url, key string, metrics []model.Metric, client *resty.Client) error {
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
		SetContext(ctx).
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
	return err != nil && !errors.Is(err, errUnexpectedStatus) && !errors.Is(err, context.Canceled)
}

func retryablePost(ctx context.Context, url, key string, batch []model.Metric, client *resty.Client, sugar *zap.SugaredLogger) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := postMetrics(ctx, url, key, batch, client)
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
		err = postMetrics(ctx, url, key, batch, client)
	}
	return err
}

func restorePollCount(counterStorage *storage.MemStorage[string, []byte], pollCount storage.Counter) {
	if pollCount > 0 {
		counterStorage.Update("PollCount", func(prev []byte) []byte {
			return storage.CounterToBytes(storage.BytesToCounter(prev) + pollCount)
		})
	}
}
