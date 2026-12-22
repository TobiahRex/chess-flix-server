package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/TobiahRex/chess-flix-server/internal/study"
)

// The client can specify only a game position. Images, evidence, and prompts are server-owned.
func positionReading(readings *study.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var position struct {
			FEN   string   `json:"fen"`
			Moves []string `json:"moves"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&position) != nil || decoder.Decode(new(any)) != io.EOF || position.FEN == "" || len(position.FEN) > 120 {
			fail(w, 400, "Provide a starting position and its moves.")
			return
		}
		if position.Moves == nil {
			position.Moves = []string{}
		}
		body, _ := json.Marshal(position)
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		var data json.RawMessage
		status := 200
		message := ""
		err := readings.Follow(ctx, study.Command{Kind: "reading", Body: body}, func(e study.Event) error {
			switch e.Type {
			case "reading":
				data = e.Data
			case "invalid", "error":
				status = 503
				if e.Type == "invalid" {
					status = 400
				}
				json.Unmarshal(e.Data, &message)
			}
			return nil
		})
		if err != nil || (status == 200 && len(data) == 0) {
			fail(w, 503, "The position reading was interrupted. Please retry.")
			return
		}
		if status != 200 {
			fail(w, status, message)
			return
		}
		jsonResponse(w, 200, data)
	}
}
