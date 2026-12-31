package main

import (
	"errors"
	"os"

	"github.com/arm/topo/internal/output/logger"
)

var errAlreadyReported = errors.New("failure already reported")

func main() {
	if err := rootCmd.Execute(); err != nil {
		if !errors.Is(err, errAlreadyReported) {
			logger.Error(err.Error())
		}
		os.Exit(1)
	}
}
