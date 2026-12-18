package config

import (
	"flag"
	"fmt"
	"os"
	"strconv"
)

const (
	defaultURL             = "localhost:8080"
	defaultPolling         = 2
	defaultReport          = 10
	defaultRateLimit       = 1
	defaultStoreInterval   = 300
	defaultFileStoragePath = "/tmp/metrics.json"
	defaultDatabaseDSN     = ""
)

type Config struct {
	URL       string
	Report    int
	Polling   int
	Key       string
	RateLimit int
}

type ServerConfig struct {
	URL             string
	StoreInterval   int
	FileStoragePath string
	Restore         bool
	DatabaseDSN     string
	Key             string
}

func NewConfig(args []string) *Config {
	urlFlag, reportFlag, pollingFlag, keyFlag, rateLimitFlag := parseFlags(args)
	url, report, polling, key, rateLimit := setVars(urlFlag, reportFlag, pollingFlag, keyFlag, rateLimitFlag)

	return &Config{
		URL:       url,
		Report:    report,
		Polling:   polling,
		Key:       key,
		RateLimit: rateLimit,
	}
}

func NewServerConfig(args []string) *ServerConfig {
	urlFlag, intervalFlag, filePathFlag, restoreFlag, databaseDSNFlag, keyFlag := parseServerFlags(args)
	url, interval, filePath, restore, databaseDSN, key := setServerVars(urlFlag, intervalFlag, filePathFlag, restoreFlag, databaseDSNFlag, keyFlag)

	return &ServerConfig{
		URL:             url,
		StoreInterval:   interval,
		FileStoragePath: filePath,
		Restore:         restore,
		DatabaseDSN:     databaseDSN,
		Key:             key,
	}
}

func parseFlags(args []string) (url string, report int, polling int, key string, rateLimit int) {
	flags := flag.NewFlagSet("agent", flag.ExitOnError)
	urlFlag := flags.String("a", defaultURL, "Server address and port")
	reportFlag := flags.Int("r", defaultReport, "Report interval")
	pollingFlag := flags.Int("p", defaultPolling, "Polling interval")
	keyFlag := flags.String("k", "", "SHA256 hashing key")
	rateLimitFlag := flags.Int("l", defaultRateLimit, "Max concurrent outgoing requests")
	flags.Parse(args)
	return *urlFlag, *reportFlag, *pollingFlag, *keyFlag, *rateLimitFlag
}

func parseServerFlags(args []string) (url string, interval int, filePath string, restore bool, databaseDSN string, key string) {
	flags := flag.NewFlagSet("server", flag.ExitOnError)
	urlFlag := flags.String("a", defaultURL, "Server address and port")
	intervalFlag := flags.Int("i", defaultStoreInterval, "Store interval")
	filePathFlag := flags.String("f", defaultFileStoragePath, "File storage path")
	restoreFlag := flags.Bool("r", true, "Restore metrics from file")
	databaseDSNFlag := flags.String("d", defaultDatabaseDSN, "DB connection")
	keyFlag := flags.String("k", "", "SHA256 hashing key")
	flags.Parse(args)
	return *urlFlag, *intervalFlag, *filePathFlag, *restoreFlag, *databaseDSNFlag, *keyFlag
}

func setVars(url string, report int, polling int, key string, rate int) (string, int, int, string, int) {
	address := url
	reportInterval := report
	pollInterval := polling
	rateLimit := rate

	if addressENV := os.Getenv("ADDRESS"); addressENV != "" {
		address = addressENV
	}
	if reportENV := os.Getenv("REPORT_INTERVAL"); reportENV != "" {
		if reportIntENV, err := strconv.Atoi(reportENV); err == nil {
			reportInterval = reportIntENV
		} else {
			fmt.Printf("Incorrect REPORT_INTERVAL=%q from ENV, instead using flag value %d\n", reportENV, reportInterval)
		}
	}
	if pollingENV := os.Getenv("POLL_INTERVAL"); pollingENV != "" {
		if pollingIntENV, err := strconv.Atoi(pollingENV); err == nil {
			pollInterval = pollingIntENV
		} else {
			fmt.Printf("Incorrect POLL_INTERVAL=%q from ENV, instead using flag value %d\n", pollingENV, pollInterval)
		}
	}
	if keyENV := os.Getenv("KEY"); keyENV != "" {
		key = keyENV
	}
	if rateLimitENV := os.Getenv("RATE_LIMIT"); rateLimitENV != "" {
		if rateLimitIntENV, err := strconv.Atoi(rateLimitENV); err == nil {
			rateLimit = rateLimitIntENV
		} else {
			fmt.Printf("Incorrect RATE_LIMIT=%q from ENV, instead using flag value %d\n", rateLimitENV, rateLimit)
		}
	}

	if reportInterval <= 0 {
		reportInterval = defaultReport
	}
	if pollInterval <= 0 {
		pollInterval = defaultPolling
	}
	if rateLimit <= 0 {
		rateLimit = defaultRateLimit
	}
	return address, reportInterval, pollInterval, key, rateLimit
}

func setServerVars(url string, interval int, filePath string, restore bool, databaseDSN string, key string) (string, int, string, bool, string, string) {
	address := url
	storeInterval := interval
	fileStoragePath := filePath
	restoreMetrics := restore
	dbDSN := databaseDSN

	if addressENV := os.Getenv("ADDRESS"); addressENV != "" {
		address = addressENV
	}
	if intervalENV := os.Getenv("STORE_INTERVAL"); intervalENV != "" {
		if intervalIntENV, err := strconv.Atoi(intervalENV); err == nil {
			storeInterval = intervalIntENV
		} else {
			fmt.Printf("Incorrect STORE_INTERVAL=%q from ENV, instead using flag value %d\n", intervalENV, storeInterval)
		}
	}
	if filePathENV := os.Getenv("FILE_STORAGE_PATH"); filePathENV != "" {
		fileStoragePath = filePathENV
	}
	if restoreENV := os.Getenv("RESTORE"); restoreENV != "" {
		if restoreBoolENV, err := strconv.ParseBool(restoreENV); err == nil {
			restoreMetrics = restoreBoolENV
		} else {
			fmt.Printf("Incorrect RESTORE=%q from ENV, instead using flag value %v\n", restoreENV, restoreMetrics)
		}
	}
	if databaseDSNENV := os.Getenv("DATABASE_DSN"); databaseDSNENV != "" {
		dbDSN = databaseDSNENV
	}
	if keyENV := os.Getenv("KEY"); keyENV != "" {
		key = keyENV
	}

	if storeInterval < 0 {
		storeInterval = defaultStoreInterval
	}
	return address, storeInterval, fileStoragePath, restoreMetrics, dbDSN, key
}
