package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TobiahRex/chess-flix-server/internal/study"
)

type Archive interface {
	Read(context.Context, string) (json.RawMessage, error)
}

type API struct {
	studies *study.Service
	archive Archive
}

func Handler(studies, readings *study.Service, archive Archive, origins []string) http.Handler {
	api := API{studies, archive}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "Server is running") })
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		if err := studies.Reset(r.Context()); err != nil {
			return
		}
		jsonResponse(w, 200, map[string]string{"message": "Stockfish reset"})
	})
	mux.HandleFunc("POST /eval/{kind}", api.analysis)
	mux.HandleFunc("POST /position-reading", positionReading(readings))
	mux.HandleFunc("GET /archive", func(w http.ResponseWriter, r *http.Request) {
		api.archiveData(w, r, "tobiahsrex/games/archives", false)
	})
	mux.HandleFunc("GET /archive/players/{username}", func(w http.ResponseWriter, r *http.Request) {
		user := r.PathValue("username")
		if !playerName.MatchString(user) {
			fail(w, 400, "Invalid player name.")
			return
		}
		api.archiveData(w, r, strings.ToLower(user), true)
	})
	mux.HandleFunc("GET /archive/{year}/{month}", func(w http.ResponseWriter, r *http.Request) {
		y, m := r.PathValue("year"), r.PathValue("month")
		year, e1 := strconv.Atoi(y)
		month, e2 := strconv.Atoi(m)
		if len(y) != 4 || len(m) != 2 || e1 != nil || e2 != nil || year < 1 || month < 1 || month > 12 {
			fail(w, 400, "Invalid archive month.")
			return
		}
		api.archiveData(w, r, "tobiahsrex/games/"+y+"/"+m, false)
	})
	allowed := map[string]bool{}
	for _, origin := range origins {
		allowed[strings.TrimSpace(origin)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
		}
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

var playerName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,50}$")

func jsonResponse(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, code int, message string) {
	jsonResponse(w, code, map[string]string{"error": message})
}

func (a API) archiveData(w http.ResponseWriter, r *http.Request, path string, portrait bool) {
	data, err := a.archive.Read(r.Context(), path)
	if err != nil {
		fail(w, 502, "Chess.com could not be reached. Please try again.")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	if portrait {
		var profile struct {
			Avatar string `json:"avatar"`
		}
		if json.Unmarshal(data, &profile) != nil {
			fail(w, 502, "Invalid player profile.")
			return
		}
		jsonResponse(w, 200, profile)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

func (a API) analysis(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if kind != "position" && kind != "game" && kind != "previews" {
		fail(w, 404, "Unknown study type.")
		return
	}
	var payload map[string]json.RawMessage
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&payload); err != nil || payload == nil {
		fail(w, 400, "Provide a JSON object.")
		return
	}
	if decoder.Decode(new(any)) != io.EOF {
		fail(w, 400, "Provide one JSON object.")
		return
	}
	canonical, _ := json.Marshal(payload)
	stream := strings.Contains(r.Header.Get("Accept"), "application/x-ndjson")
	projection := study.NewProjection()
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	started := false
	err := a.studies.Follow(ctx, study.Command{Kind: kind, Body: canonical}, func(e study.Event) error {
		if stream {
			if !started {
				w.Header().Set("Content-Type", "application/x-ndjson")
				w.Header().Set("Cache-Control", "no-store")
				started = true
				if e.Type == "invalid" {
					w.WriteHeader(400)
				} else if e.Type == "error" {
					w.WriteHeader(503)
				}
			}
			if err := json.NewEncoder(w).Encode(e); err != nil {
				return err
			}
			return http.NewResponseController(w).Flush()
		}
		switch e.Type {
		case "error", "invalid":
			var msg string
			json.Unmarshal(e.Data, &msg)
			status := 503
			if e.Type == "invalid" {
				status = 400
			}
			fail(w, status, msg)
			started = true
		case "done":
			jsonResponse(w, 200, projection.Result(kind))
			started = true
		default:
			return projection.Apply(e)
		}
		return nil
	})
	if err != nil && r.Context().Err() == nil {
		if !started {
			fail(w, 503, "Analysis interrupted. Please retry.")
		} else if stream && errors.Is(err, context.DeadlineExceeded) {
			json.NewEncoder(w).Encode(study.Event{Type: "error", Data: json.RawMessage(`"Analysis timed out."`)})
		}
	}
}
