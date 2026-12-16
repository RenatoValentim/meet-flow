package main

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/RenatoValentim/meet-flow/internal/secretbox"
)

const (
	envDatabaseURL            = "MEET_FLOW_DATABASE_URL"
	envApplicationDatabaseURL = "MEET_FLOW_APPLICATION_DATABASE_URL"
	envSecondFactorKey        = "MEET_FLOW_SECOND_FACTOR_KEY"
	envListenAddress          = "MEET_FLOW_LISTEN_ADDRESS"
	envTrustedProxy           = "MEET_FLOW_TRUSTED_PROXY"
)

func requireSetting(getenv func(string) string, key string) (string, error) {
	value := getenv(key)
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return value, nil
}

func secondFactorKey(getenv func(string) string) ([]byte, error) {
	return base64Key(getenv, envSecondFactorKey)
}

func base64Key(getenv func(string) string, name string) ([]byte, error) {
	encoded, err := requireSetting(getenv, name)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != secretbox.KeySize {
		return nil, errors.New(name + " must be the base64 encoding of 32 bytes")
	}
	return key, nil
}
