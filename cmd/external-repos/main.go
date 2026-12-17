package main

import (
	"context"
	"fmt"
	"os"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/external_repos"
	"github.com/rs/zerolog/log"
)

func main() {
	config.Load()
	config.ConfigureLogging()
	if len(os.Args) != 2 || os.Args[1] != "import" {
		usage()
	}
	if err := external_repos.RunImport(context.Background()); err != nil {
		log.Error().Err(err).Msg("lightwell repository import failed")
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: external-repos import\n")
	os.Exit(1)
}
