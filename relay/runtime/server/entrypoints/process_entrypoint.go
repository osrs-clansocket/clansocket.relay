package main

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"strconv"

	"relay/core/constants"
)

func devAddress(words []string) (string, error) {
	if len(words) == 0 {
		return net.JoinHostPort(constants.DevHost, constants.DevPort), nil
	}
	port, err := strconv.ParseUint(words[0], 10, 16)
	if err != nil || port < constants.DevPortLeast || len(words) > 1 {
		return "", errors.New("a development start takes one port from 1024 to 65535, or none")
	}
	return net.JoinHostPort(constants.DevHost, strconv.FormatUint(port, 10)), nil
}

func bootValues(dev bool, words []string) (string, string, error) {
	if dev {
		if os.Getenv("CLANSOCKET_ADDR") != "" || os.Getenv("CLANSOCKET_SIGNING_SEED") != "" {
			return "", "", errors.New("a development start takes no CLANSOCKET_ADDR or CLANSOCKET_SIGNING_SEED")
		}
		addr, err := devAddress(words[1:])
		if err != nil {
			return "", "", err
		}
		raw := make([]byte, constants.DevSeedBytes)
		if _, err := rand.Read(raw); err != nil {
			return "", "", err
		}
		return addr, base64.RawURLEncoding.EncodeToString(raw), nil
	}
	addr, err := requireEnv("CLANSOCKET_ADDR")
	if err != nil {
		return "", "", err
	}
	seed, err := requireEnv("CLANSOCKET_SIGNING_SEED")
	if err != nil {
		return "", "", err
	}
	return addr, seed, nil
}

func requireEnv(name string) (string, error) {
	v := os.Getenv(name)
	if v == "" {
		return "", errors.New(name + " is required")
	}
	return v, nil
}
