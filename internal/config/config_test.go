package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

var (
	addressVarName           = "ADDRESS"
	reportVarName            = "REPORT_INTERVAL"
	pollingVarName           = "POLL_INTERVAL"
	storeIntervalVarName     = "STORE_INTERVAL"
	fileStoragePathVarName   = "FILE_STORAGE_PATH"
	restoreVarName           = "RESTORE"
	databaseDSNVarName       = "DATABASE_DSN"
	keyVarName               = "KEY"
	rateLimitVarName         = "RATE_LIMIT"
	defaulTestURL            = "localhost:8080"
	defaultTestReport        = 10
	defaultTestPolling       = 2
	defaultTestStoreInterval = 300
	defaultTestRateLimit     = 1
)

func TestNewConfigDefaults(t *testing.T) {
	t.Setenv(keyVarName, "")
	t.Setenv(rateLimitVarName, "")
	testConfig := NewConfig(nil)
	assert.Equal(t, defaulTestURL, testConfig.URL)
	assert.Equal(t, defaultTestReport, testConfig.Report)
	assert.Equal(t, defaultTestPolling, testConfig.Polling)
	assert.Empty(t, testConfig.Key)
	assert.Equal(t, defaultTestRateLimit, testConfig.RateLimit)
}

func clearServerEnv(t *testing.T) {
	t.Helper()
	t.Setenv(addressVarName, "")
	t.Setenv(storeIntervalVarName, "")
	t.Setenv(fileStoragePathVarName, "")
	t.Setenv(restoreVarName, "")
	t.Setenv(databaseDSNVarName, "")
	t.Setenv(keyVarName, "")
	t.Setenv(rateLimitVarName, "")
}

func TestNewServerConfigDefaults(t *testing.T) {
	clearServerEnv(t)
	testConfig := NewServerConfig(nil)
	assert.Equal(t, defaulTestURL, testConfig.URL)
	assert.Equal(t, defaultTestStoreInterval, testConfig.StoreInterval)
	assert.Equal(t, defaultFileStoragePath, testConfig.FileStoragePath)
	assert.True(t, testConfig.Restore)
	assert.Empty(t, testConfig.DatabaseDSN)
	assert.Empty(t, testConfig.Key)
}

func TestNewConfigFlags(t *testing.T) {
	clearServerEnv(t)
	testConfig := NewConfig([]string{
		"-a=localhost:1234",
		"-r=12",
		"-p=5",
		"-k=test-secret-key",
		"-l=4",
	})
	assert.Equal(t, "localhost:1234", testConfig.URL)
	assert.Equal(t, 12, testConfig.Report)
	assert.Equal(t, 5, testConfig.Polling)
	assert.Equal(t, "test-secret-key", testConfig.Key)
	assert.Equal(t, 4, testConfig.RateLimit)
}

func TestNewServerConfigFlags(t *testing.T) {
	clearServerEnv(t)
	testConfig := NewServerConfig([]string{
		"-a=localhost:3333",
		"-i=15",
		"-f=/tmp/flag.json",
		"-r=false",
		"-d=postgres://flag-dsn",
		"-k=test-secret-key",
	})
	assert.Equal(t, "localhost:3333", testConfig.URL)
	assert.Equal(t, 15, testConfig.StoreInterval)
	assert.Equal(t, "/tmp/flag.json", testConfig.FileStoragePath)
	assert.False(t, testConfig.Restore)
	assert.Equal(t, "postgres://flag-dsn", testConfig.DatabaseDSN)
	assert.Equal(t, "test-secret-key", testConfig.Key)
}

func TestAgentEnvValuePriority(t *testing.T) {
	t.Setenv(addressVarName, "localhost:9191")
	t.Setenv(reportVarName, "30")
	t.Setenv(pollingVarName, "7")
	t.Setenv(keyVarName, "test-secret-key")
	t.Setenv(rateLimitVarName, "6")

	agentConfig := NewConfig([]string{
		"-a=localhost:1234",
		"-r=12",
		"-p=5",
		"-k=flag-test-secret-key",
		"-l=2",
	})
	assert.Equal(t, "localhost:9191", agentConfig.URL)
	assert.Equal(t, 30, agentConfig.Report)
	assert.Equal(t, 7, agentConfig.Polling)
	assert.Equal(t, "test-secret-key", agentConfig.Key)
	assert.Equal(t, 6, agentConfig.RateLimit)
}

func TestServerEnvValuePriority(t *testing.T) {
	t.Setenv(addressVarName, "localhost:9080")
	t.Setenv(storeIntervalVarName, "60")
	t.Setenv(fileStoragePathVarName, "/tmp/env-metrics.json")
	t.Setenv(restoreVarName, "false")
	t.Setenv(databaseDSNVarName, "postgres://env-dsn")
	t.Setenv(keyVarName, "test-secret-key")

	serverConfig := NewServerConfig([]string{
		"-a=localhost:1234",
		"-i=15",
		"-f=/tmp/flag.json",
		"-r=true",
		"-d=postgres://flag-dsn",
		"-k=flag-test-secret-key",
	})
	assert.Equal(t, "localhost:9080", serverConfig.URL)
	assert.Equal(t, 60, serverConfig.StoreInterval)
	assert.Equal(t, "/tmp/env-metrics.json", serverConfig.FileStoragePath)
	assert.False(t, serverConfig.Restore)
	assert.Equal(t, "postgres://env-dsn", serverConfig.DatabaseDSN)
	assert.Equal(t, "test-secret-key", serverConfig.Key)
}

func TestSetVars(t *testing.T) {
	tests := []struct {
		name              string
		addressENV        string
		reportENV         string
		pollingENV        string
		rateLimitENV      string
		urlFlag           string
		reportFlag        int
		pollingFlag       int
		expectedURL       string
		expectedReport    int
		expectedPolling   int
		expectedRateLimit int
	}{
		{
			name:              "Piority for values from ENV",
			addressENV:        "localhost:1111",
			reportENV:         "15",
			pollingENV:        "6",
			urlFlag:           defaulTestURL,
			reportFlag:        defaultTestReport,
			pollingFlag:       defaultTestPolling,
			rateLimitENV:      "3",
			expectedURL:       "localhost:1111",
			expectedReport:    15,
			expectedPolling:   6,
			expectedRateLimit: 3,
		},
		{
			name:              "Priority for values from flags if from ENV incorrect",
			reportENV:         "test",
			pollingENV:        "test",
			rateLimitENV:      "0",
			addressENV:        "",
			urlFlag:           defaulTestURL,
			reportFlag:        defaultTestReport,
			pollingFlag:       defaultTestPolling,
			expectedURL:       defaulTestURL,
			expectedReport:    defaultTestReport,
			expectedPolling:   defaultTestPolling,
			expectedRateLimit: defaultTestRateLimit,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(addressVarName, test.addressENV)
			t.Setenv(reportVarName, test.reportENV)
			t.Setenv(pollingVarName, test.pollingENV)
			t.Setenv(rateLimitVarName, test.rateLimitENV)

			url, report, polling, key, rateLimit := setVars(test.urlFlag, test.reportFlag, test.pollingFlag, "", defaultTestRateLimit)
			assert.Equal(t, test.expectedURL, url)
			assert.Equal(t, test.expectedReport, report)
			assert.Equal(t, test.expectedPolling, polling)
			assert.Empty(t, key)
			assert.Equal(t, test.expectedRateLimit, rateLimit)
		})
	}
}

func TestSetServerVars(t *testing.T) {
	tests := []struct {
		name                string
		addressENV          string
		storeIntervalENV    string
		fileStoragePathENV  string
		restoreENV          string
		databaseDSNENV      string
		urlFlag             string
		storeIntervalFlag   int
		fileStoragePathFlag string
		restoreFlag         bool
		databaseDSNFlag     string
		expectedURL         string
		expectedInterval    int
		expectedFilePath    string
		expectedRestore     bool
		expectedDatabaseDSN string
	}{
		{
			name:                "Priority for values from ENV",
			addressENV:          "localhost:2222",
			storeIntervalENV:    "60",
			fileStoragePathENV:  "/tmp/env-metrics.json",
			restoreENV:          "false",
			databaseDSNENV:      "postgres://env-dsn",
			urlFlag:             defaulTestURL,
			storeIntervalFlag:   defaultTestStoreInterval,
			fileStoragePathFlag: defaultFileStoragePath,
			restoreFlag:         true,
			databaseDSNFlag:     "",
			expectedURL:         "localhost:2222",
			expectedInterval:    60,
			expectedFilePath:    "/tmp/env-metrics.json",
			expectedRestore:     false,
			expectedDatabaseDSN: "postgres://env-dsn",
		},
		{
			name:                "Priority for values from flags if from ENV incorrect",
			addressENV:          "",
			storeIntervalENV:    "test",
			fileStoragePathENV:  "",
			restoreENV:          "test",
			databaseDSNENV:      "",
			urlFlag:             defaulTestURL,
			storeIntervalFlag:   42,
			fileStoragePathFlag: "/tmp/flag-metrics.json",
			restoreFlag:         false,
			databaseDSNFlag:     "postgres://flag-dsn",
			expectedURL:         defaulTestURL,
			expectedInterval:    42,
			expectedFilePath:    "/tmp/flag-metrics.json",
			expectedRestore:     false,
			expectedDatabaseDSN: "postgres://flag-dsn",
		},
		{
			name:                "Invalid store interval from ENV",
			storeIntervalENV:    "-5",
			urlFlag:             defaulTestURL,
			storeIntervalFlag:   defaultTestStoreInterval,
			fileStoragePathFlag: defaultFileStoragePath,
			restoreFlag:         true,
			expectedURL:         defaulTestURL,
			expectedInterval:    defaultTestStoreInterval,
			expectedFilePath:    defaultFileStoragePath,
			expectedRestore:     true,
			expectedDatabaseDSN: "",
		},
		{
			name:                "Zero store interval is correct",
			storeIntervalENV:    "0",
			urlFlag:             defaulTestURL,
			storeIntervalFlag:   defaultTestStoreInterval,
			fileStoragePathFlag: defaultFileStoragePath,
			restoreFlag:         true,
			expectedURL:         defaulTestURL,
			expectedInterval:    0,
			expectedFilePath:    defaultFileStoragePath,
			expectedRestore:     true,
			expectedDatabaseDSN: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			clearServerEnv(t)
			t.Setenv(addressVarName, test.addressENV)
			t.Setenv(storeIntervalVarName, test.storeIntervalENV)
			t.Setenv(fileStoragePathVarName, test.fileStoragePathENV)
			t.Setenv(restoreVarName, test.restoreENV)
			t.Setenv(databaseDSNVarName, test.databaseDSNENV)

			url, interval, filePath, restore, dsn, key := setServerVars(
				test.urlFlag, test.storeIntervalFlag, test.fileStoragePathFlag, test.restoreFlag, test.databaseDSNFlag, "")
			assert.Equal(t, test.expectedURL, url)
			assert.Equal(t, test.expectedInterval, interval)
			assert.Equal(t, test.expectedFilePath, filePath)
			assert.Equal(t, test.expectedRestore, restore)
			assert.Equal(t, test.expectedDatabaseDSN, dsn)
			assert.Empty(t, key)
		})
	}
}
