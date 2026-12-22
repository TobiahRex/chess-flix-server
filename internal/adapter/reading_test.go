package adapter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/TobiahRex/chess-flix-server/internal/study"
)

type sceneFixture struct{}

func (sceneFixture) Run(_ context.Context, _ study.Command, emit func(study.Event)) error {
	emit(study.Event{Type: "scene", Data: json.RawMessage(`{"facts":{"turn":"Black"},"png":"aW1hZ2U="}`)})
	emit(study.Event{Type: "done"})
	return nil
}
func (sceneFixture) Reset(context.Context) error { return nil }

type modelTransport func(*http.Request) (*http.Response, error)

func (f modelTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReadingRequiresImageAndCachesOnlyCompletedResponses(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: modelTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var payload struct {
			Input []struct {
				Content []struct {
					Type, Text string
					URL        string `json:"image_url"`
				}
			}
			Store bool
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if r.URL.Path != "/v1/responses" || payload.Store || len(payload.Input) != 1 || len(payload.Input[0].Content) != 2 {
			t.Fatal("invalid model request")
		}
		parts := payload.Input[0].Content
		if parts[0].Text != `{"turn":"Black"}` || parts[1].Type != "input_image" || parts[1].URL != "data:image/png;base64,aW1hZ2U=" {
			t.Fatal("missing image or board evidence")
		}
		answer := `{"status":"incomplete","output":[]}`
		if calls > 1 {
			answer = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Black has room to move."}]}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(answer)), Header: http.Header{}}, nil
	})}
	reader := study.New(NewPositionReader(study.New(sceneFixture{}, 4096), client, "test", "vision-test"), 4096)
	for _, want := range []string{"error", "reading", "reading"} {
		got := ""
		err := reader.Follow(context.Background(), study.Command{Kind: "reading", Body: json.RawMessage(`{}`)}, func(e study.Event) error {
			if e.Type != "done" {
				got = e.Type
			}
			return nil
		})
		if err != nil || got != want {
			t.Fatalf("expected %s, got %s (%v)", want, got, err)
		}
	}
	if calls != 2 {
		t.Fatalf("wanted 2 model calls; got %d", calls)
	}
}
