package main

import (
	"testing"
	"time"
)

func TestValidateConfigRequiresPathAndPositiveOrderedDelays(t *testing.T) {
	valid := appConfig{
		listingsPath: "/tmp/listings",
		minDelay:     30 * time.Second,
		maxDelay:     60 * time.Second,
	}

	tests := []struct {
		name    string
		config  appConfig
		wantErr bool
	}{
		{name: "valid config", config: valid},
		{name: "missing listings path", config: appConfig{minDelay: valid.minDelay, maxDelay: valid.maxDelay}, wantErr: true},
		{name: "missing minimum delay", config: appConfig{listingsPath: valid.listingsPath, maxDelay: valid.maxDelay}, wantErr: true},
		{name: "missing maximum delay", config: appConfig{listingsPath: valid.listingsPath, minDelay: valid.minDelay}, wantErr: true},
		{name: "maximum below minimum", config: appConfig{listingsPath: valid.listingsPath, minDelay: valid.maxDelay, maxDelay: valid.minDelay}, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateConfig(test.config)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateConfig() error = %v, wantErr %t", err, test.wantErr)
			}
		})
	}
}

func TestRandomizedDelayStaysWithinConfiguredBounds(t *testing.T) {
	minDelay, maxDelay := 3*time.Second, 8*time.Second
	for range 100 {
		delay := randomizedDelay(minDelay, maxDelay)
		if delay < minDelay || delay > maxDelay {
			t.Fatalf("randomizedDelay() = %s, outside [%s, %s]", delay, minDelay, maxDelay)
		}
	}
}
