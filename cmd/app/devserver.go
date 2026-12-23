//go:build devserver

// With the devserver tag the window opens in a browser instead, always on a
// copy of the data: go run -tags devserver ./cmd/app
package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"session-migrator/internal/migrate"
)

const shim = `window.go={main:{App:new Proxy({},{get:(_,m)=>async(...a)=>{
const r=await fetch('/call/'+m,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(a)});
const j=await r.json();if(j.error)throw j.error;return j.result}})}};`

func main() {
	paths, err := migrate.DefaultPaths()
	if err != nil {
		log.Fatal(err)
	}
	if !paths.Custom {
		log.Fatal("devserver works only on a copy: set MIGRATOR_SESSIONS_ROOT")
	}
	app := &App{paths: paths}
	files := http.FileServer(http.Dir(frontend))
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			files.ServeHTTP(w, r)
			return
		}
		page, err := os.ReadFile(filepath.Join(frontend, "index.html"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// The real window gets the same object from Wails.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(bytes.Replace(page, []byte("<head>"), []byte("<head><script>"+shim+"</script>"), 1))
	})
	http.HandleFunc("POST /call/{method}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var args []json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&args)
		text := func(i int) (s string) {
			if i < len(args) {
				_ = json.Unmarshal(args[i], &s)
			}
			return
		}
		var result any
		var err error
		switch r.PathValue("method") {
		case "Load":
			result, err = app.Load()
		case "Running":
			result, err = app.Running()
		case "Plan":
			result, err = app.Plan(text(0), text(1))
		case "Migrate":
			var names []string
			if len(args) > 2 {
				_ = json.Unmarshal(args[2], &names)
			}
			result, err = app.Migrate(text(0), text(1), names)
		case "Undo":
			result, err = app.Undo(text(0))
		default:
			http.NotFound(w, r)
			return
		}
		out := map[string]any{"result": result}
		if err != nil {
			out = map[string]any{"error": err.Error()}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "34116"
	}
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, nil))
}

// frontend is found next to the sources, so the server starts from any folder.
var frontend = func() string {
	if d := os.Getenv("MIGRATOR_FRONTEND"); d != "" {
		return d
	}
	return "cmd/app/frontend"
}()
