package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails serves the Vite bundle from the executable in production.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Registering the events gives the frontend typed payloads.
	application.RegisterEvent[PingUpdate](pingProgress)
	application.RegisterEvent[RouteUpdate](routeProgress)
}

func main() {
	app := application.New(application.Options{
		Name:        "Tracivra",
		Description: "DNS, registration, and reachability diagnostics for one domain or IP",
		Services: []application.Service{
			application.NewService(NewDiagnostics()),
			application.NewService(&Preferences{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	// "/" loads the Vue entry page through the Wails asset server.
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Tracivra",
		Width:     1280,
		Height:    860,
		MinWidth:  380,
		MinHeight: 580,
		URL:       "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
