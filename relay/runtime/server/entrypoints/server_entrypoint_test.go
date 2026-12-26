package main

import "testing"

func TestADevelopmentStartListensOnTheLoopbackAddressAlone(t *testing.T) {
	t.Setenv("CLANSOCKET_ADDR", "")
	t.Setenv("CLANSOCKET_SIGNING_SEED", "")
	for _, planted := range []struct {
		words   []string
		address string
	}{
		{nil, "127.0.0.1:18787"},
		{[]string{"1024"}, "127.0.0.1:1024"},
		{[]string{"18799"}, "127.0.0.1:18799"},
		{[]string{"65535"}, "127.0.0.1:65535"},
		{[]string{""}, ""},
		{[]string{"0"}, ""},
		{[]string{"1023"}, ""},
		{[]string{"65536"}, ""},
		{[]string{"-18799"}, ""},
		{[]string{"abc"}, ""},
		{[]string{"0.0.0.0:18799"}, ""},
		{[]string{"18799", "18800"}, ""},
	} {
		address, seed, err := bootValues(true, append([]string{"-dev"}, planted.words...))
		if address != planted.address {
			t.Errorf("%q listens on %q, want %q", planted.words, address, planted.address)
		}
		if refused := planted.address == ""; refused != (err != nil) || refused != (seed == "") {
			t.Errorf("%q answers the error %v", planted.words, err)
		}
	}
}

func TestADevelopmentStartRefusesTheValuesOfADeployment(t *testing.T) {
	for _, name := range []string{"CLANSOCKET_ADDR", "CLANSOCKET_SIGNING_SEED"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("CLANSOCKET_ADDR", "")
			t.Setenv("CLANSOCKET_SIGNING_SEED", "")
			t.Setenv(name, "planted")
			if address, _, err := bootValues(true, []string{"-dev"}); err == nil {
				t.Errorf("the start listens on %q", address)
			}
		})
	}
}
