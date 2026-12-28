package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/external_repos"
	"github.com/rs/zerolog/log"
)

func main() {
	config.Load()
	config.ConfigureLogging()
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "import":
		if len(os.Args) != 2 {
			usage()
		}
		if err := external_repos.RunImport(context.Background()); err != nil {
			log.Error().Err(err).Msg("lightwell repository import failed")
			os.Exit(1)
		}
	case "import-lightwell-packages":
		opts, err := packageImportOptions(os.Args[2:])
		if err != nil {
			fmt.Fprintf(os.Stderr, "external-repos: %v\n", err)
			os.Exit(1)
		}
		if err := external_repos.RunPackageImport(context.Background(), opts); err != nil {
			log.Error().Err(err).Msg("lightwell package import failed")
			os.Exit(1)
		}
	default:
		usage()
	}
}

func packageImportOptions(args []string) (external_repos.PackageImportOptions, error) {
	fs := flag.NewFlagSet("import-lightwell-packages", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "Re-import matching repositories regardless of the stored state token")
	ecosystem := fs.String("ecosystem", "", "Limit to one ecosystem: maven or python. Default is both")
	repository := fs.String("repository", "", "Limit to one repository name")
	if err := fs.Parse(args); err != nil {
		return external_repos.PackageImportOptions{}, err
	}
	return external_repos.PackageImportOptions{
		Force:      *force,
		Ecosystem:  *ecosystem,
		Repository: *repository,
	}, nil
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: external-repos import\n")
	fmt.Fprintf(os.Stderr, "       external-repos import-lightwell-packages [--force] [--ecosystem maven|python] [--repository name]\n")
	os.Exit(1)
}
