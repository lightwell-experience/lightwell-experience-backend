// Package api embeds the generated OpenAPI document.
package api

import "embed"

//go:embed openapi.json
var fs embed.FS

func Openapi() ([]byte, error) {
	return fs.ReadFile("openapi.json")
}
