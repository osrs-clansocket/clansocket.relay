package main

import (
	"fmt"
	"os"

	"relay/core/converters"
)

const (
	iconSource  = "../brand/presentation/assets/icon.asset.ico"
	badgeSource = "../brand/presentation/assets/badge.asset.png"
	iconPath    = "presentation/assets/icon.asset.ico"
	badgePath   = "presentation/assets/badge.asset.png"
)

type asset struct {
	source string
	target string
	derive func([]byte) ([]byte, error)
}

var assets = []asset{
	{iconSource, iconPath, converters.SmallIcon},
	{badgeSource, badgePath, converters.Badge},
}

func derived(a asset) ([]byte, error) {
	source, err := os.ReadFile(a.source)
	if err != nil {
		return nil, err
	}
	return a.derive(source)
}

func main() {
	for _, a := range assets {
		data, err := derived(a)
		if err != nil {
			fmt.Fprintf(os.Stderr, "icon: %s: %v\n", a.source, err)
			os.Exit(1)
		}
		if err := os.WriteFile(a.target, data, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "icon: %s: %v\n", a.target, err)
			os.Exit(1)
		}
		fmt.Println("wrote", a.target)
	}
}
