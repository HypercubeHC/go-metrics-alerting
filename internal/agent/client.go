package agent

import (
	"context"
	"os"
	"time"

	"go.uber.org/zap"
	"resty.dev/v3"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/config"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

const (
	gauge   = "gauge"
	counter = "counter"
)

func createStorages() map[string]*storage.MemStorage[string, []byte] {
	return map[string]*storage.MemStorage[string, []byte]{
		gauge:   storage.New[string, []byte](),
		counter: storage.New[string, []byte](),
	}
}

func Run() {
	conf := config.NewConfig(os.Args[1:])

	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	sugar := logger.Sugar()
	defer logger.Sync()

	sugar.Infof("Agent started. Server: %s. Polling interval: %d sec. Report interval: %d sec. Rate limit: %d.",
		conf.URL, conf.Polling, conf.Report, conf.RateLimit)

	client := resty.New().SetTimeout(10 * time.Second)
	ctx := context.Background()
	storages := createStorages()

	go getMetrics(
		ctx,
		time.Duration(conf.Polling)*time.Second,
		storages,
	)
	go getSystemMetrics(
		ctx,
		time.Duration(conf.Polling)*time.Second,
		storages[gauge],
		sugar,
	)
	go sendMetrics(
		ctx,
		conf.URL,
		conf.Key,
		conf.RateLimit,
		time.Duration(conf.Report)*time.Second,
		client,
		storages,
		sugar,
	)

	<-ctx.Done()
}
