package main

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

func main() {
	app := NewApp()
	webRoot := canonicalWebRoot()
	err := wails.Run(&options.App{
		Title:  "MIMIC",
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Assets: webRoot,
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind:          []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}

func canonicalWebRoot() fs.FS {
	candidates := []string{"../web", "./web", "../../web", "../../../web"}
	if executable, err := os.Executable(); err == nil {
		for dir := filepath.Dir(executable); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			candidates = append(candidates, filepath.Join(dir, "web"))
		}
	}
	for _, candidate := range candidates {
		path, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(path, "index.html")); err == nil {
			return os.DirFS(path)
		}
	}
	return os.DirFS("../web")
}
