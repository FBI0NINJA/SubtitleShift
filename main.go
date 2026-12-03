package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var indexHTML []byte

const idleLimit = 45 * time.Minute

func main() {
	in := flag.String("in", "", "file or folder to retime; runs without opening a window")
	shift := flag.Int64("shift", 0, "shift in milliseconds (can be negative)")
	scale := flag.Float64("scale", 1, "speed factor, for example 25/23.976 = 1.042709")
	recursive := flag.Bool("recursive", false, "include subfolders")
	mode := flag.String("mode", "copy", "copy (writes a new file) or overwrite (keeps a .bak)")
	suffix := flag.String("suffix", ".shifted", "suffix for the new file in copy mode")
	drop := flag.Bool("drop", true, "drop cues that end at or before zero")
	port := flag.Int("port", 0, "port for the window (0 picks a free one)")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser on start")
	flag.Parse()

	if *in != "" {
		opts := Options{Root: *in, Recursive: *recursive, Scale: *scale, OffsetMS: *shift, Mode: *mode, Suffix: *suffix, DropNegative: *drop}
		results, err := Apply(opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, "SubtitleShift:", err)
			os.Exit(1)
		}
		ok := 0
		for _, r := range results {
			if r.Error != "" {
				fmt.Printf("  %-40s %s\n", r.Name, r.Error)
				continue
			}
			ok++
			line := fmt.Sprintf("  %-40s %d cues", r.Name, r.Cues)
			if r.Dropped > 0 {
				line += fmt.Sprintf(", %d dropped", r.Dropped)
			}
			if r.Out != "" {
				line += " -> " + r.Out
			}
			fmt.Println(line)
		}
		fmt.Printf("%d of %d files written.\n", ok, len(results))
		return
	}

	start := ""
	if args := flag.Args(); len(args) > 0 {
		start = args[0]
	}
	if err := serve(*port, *noBrowser, start); err != nil {
		fmt.Fprintln(os.Stderr, "SubtitleShift could not start:", err)
		os.Exit(1)
	}
}

type server struct {
	mu   sync.Mutex
	last time.Time
}

func (s *server) touch() {
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
}

func (s *server) idleFor() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.last)
}

func serve(port int, noBrowser bool, startPath string) error {
	hideConsole()

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil && port != 0 {
		return err
	}
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
	}
	url := "http://" + ln.Addr().String() + "/"

	srv := &server{last: time.Now()}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})

	mux.HandleFunc("/api/startup", func(w http.ResponseWriter, r *http.Request) {
		srv.touch()
		writeJSON(w, map[string]any{"root": startPath})
	})

	mux.HandleFunc("/api/scan", func(w http.ResponseWriter, r *http.Request) {
		srv.touch()
		var req struct {
			Root      string `json:"root"`
			Recursive bool   `json:"recursive"`
			Suffix    string `json:"suffix"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if req.Suffix == "" {
			req.Suffix = ".shifted"
		}
		files, err := Scan(req.Root, req.Recursive, ".bak", req.Suffix)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"files": files})
	})

	mux.HandleFunc("/api/preview", func(w http.ResponseWriter, r *http.Request) {
		srv.touch()
		var req struct {
			Root         string  `json:"root"`
			Recursive    bool    `json:"recursive"`
			Scale        float64 `json:"scale"`
			OffsetMS     int64   `json:"offsetMs"`
			DropNegative bool    `json:"dropNegative"`
			Suffix       string  `json:"suffix"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if req.Suffix == "" {
			req.Suffix = ".shifted"
		}
		files, err := Scan(req.Root, req.Recursive, ".bak", req.Suffix)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, preview(files, req.Scale, req.OffsetMS, req.DropNegative))
	})

	mux.HandleFunc("/api/apply", func(w http.ResponseWriter, r *http.Request) {
		srv.touch()
		var opts Options
		if err := json.NewDecoder(r.Body).Decode(&opts); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		results, err := Apply(opts)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"results": results})
	})

	mux.HandleFunc("/api/quit", func(w http.ResponseWriter, r *http.Request) {
		srv.touch()
		w.Write([]byte(`{"ok":true}`))
		go func() {
			time.Sleep(300 * time.Millisecond)
			os.Exit(0)
		}()
	})

	httpSrv := &http.Server{Handler: mux}

	go func() {
		for range time.Tick(time.Minute) {
			if srv.idleFor() > idleLimit {
				os.Exit(0)
			}
		}
	}()

	fmt.Println("SubtitleShift is running at", url)
	fmt.Println("Close the browser tab when you are done; the app stops on its own after a while.")
	if !noBrowser {
		openBrowser(url)
	}
	return httpSrv.Serve(ln)
}

// preview retimes the first readable file in memory and shows the first cues before and after.
func preview(files []FileInfo, scale float64, offsetMS int64, dropNegative bool) map[string]any {
	if scale <= 0 {
		scale = 1
	}
	out := map[string]any{"files": len(files), "cues": 0, "dropped": 0, "rows": []any{}}
	total := 0
	for _, f := range files {
		total += f.Cues
	}
	out["cues"] = total
	var pick *FileInfo
	for i := range files {
		if files[i].Error == "" {
			pick = &files[i]
			break
		}
	}
	if pick == nil {
		out["error"] = "no readable .srt files"
		return out
	}
	data, err := os.ReadFile(pick.Path)
	if err != nil {
		out["error"] = "cannot read the file"
		return out
	}
	sub, err := Parse(data)
	if err != nil {
		out["error"] = "no cues found"
		return out
	}
	before := make([]string, 0, 8)
	for i, c := range sub.Cues {
		if i >= 8 {
			break
		}
		before = append(before, Stamp(c.StartMS)+" --> "+Stamp(c.EndMS))
	}
	dropped := sub.Retime(scale, offsetMS, dropNegative)
	rows := make([]map[string]any, 0, 8)
	for i, c := range sub.Cues {
		if i >= 8 {
			break
		}
		rows = append(rows, map[string]any{
			"before": before[i],
			"after":  Stamp(c.StartMS) + " --> " + Stamp(c.EndMS),
			"text":   strings.Join(c.Text, " "),
		})
	}
	out["name"] = pick.Name
	out["rows"] = rows
	out["dropped"] = dropped
	out["fileTotal"] = len(before) + dropped
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func openBrowser(url string) {
	if runtime.GOOS == "windows" {
		openURLWindows(url)
		return
	}
	for _, name := range []string{"xdg-open", "open"} {
		if _, err := exec.LookPath(name); err == nil {
			exec.Command(name, url).Start()
			return
		}
	}
	log.Println("open this address in your browser:", url)
}
