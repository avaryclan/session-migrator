//go:build !devserver

// Command app is the desktop window of the tool.
package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"session-migrator/internal/migrate"
)

//go:embed frontend
var files embed.FS

func main() {
	paths, err := migrate.DefaultPaths()
	if err != nil {
		log.Fatal(err)
	}
	assets, err := fs.Sub(files, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	err = wails.Run(&options.App{
		Title:       "Session Migrator",
		Width:       920,
		Height:      760,
		MinWidth:    640,
		MinHeight:   520,
		AssetServer: &assetserver.Options{Assets: assets},
		Bind:        []interface{}{&App{paths: paths}},
	})
	if err != nil {
		log.Fatal(err)
	}
}
