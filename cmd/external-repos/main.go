package main

import (
	"fmt"
	"os"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
)

func main() {
	config.Load()
	config.ConfigureLogging()
	usage()
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: external-repos <command>\n\nNo commands are registered.\n")
	os.Exit(1)
}
