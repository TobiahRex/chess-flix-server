// PositionReader combines a rules-checked diagram with a vision-language model.
// The engine worker is released before waiting for the network response.
package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/TobiahRex/chess-flix-server/internal/study"
)

const readingInstructions = `You are sitting beside a friend who knows how the pieces move but does not read chess notation. They ask "What is happening here, and why does it feel that way?" Look at the board image and use the verified facts. Write one compact paragraph of two or three short sentences, under 65 words. Begin with what matters most right now. Ground that feeling in something the reader can see: which piece has room, which king has lost cover, who must respond, or why both sides still have time. Identify pieces by name and color. Describe a possible next turn only if it clarifies the situation. Treat the engine line as a possibility; distinguish danger from an attack already happening. If the game has ended, explain the result instead of suggesting another move. If the board is quiet, say why. Use everyday English. Omit square names, move notation, scores, percentages, numeric evaluations, headings, stock phrases and decorative metaphors. Do not guess a player's intention or invent a threat. Return only the paragraph.`

type PositionReader struct {
	scenes     *study.Service
	client     *http.Client
	key, model string
	mu         sync.Mutex
	window     time.Time
	used       int
	slots      chan struct{}
}

func NewPositionReader(scenes *study.Service, client *http.Client, key, model string) *PositionReader {
	return &PositionReader{scenes: scenes, client: client, key: key, model: model, slots: make(chan struct{}, 4)}
}

// Only uncached, valid positions count toward the shared per-instance model request limit.
func (reader *PositionReader) allow() bool {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if time.Since(reader.window) >= time.Minute {
		reader.used = 0
		reader.window = time.Now()
	}
	if reader.used >= 30 {
		return false
	}
	reader.used++
	return true
}

func readingError(emit func(study.Event), message string) {
	raw, _ := json.Marshal(message)
	emit(study.Event{Type: "error", Data: raw})
}

func (reader *PositionReader) Run(ctx context.Context, cmd study.Command, emit func(study.Event)) error {
	if reader.key == "" {
		readingError(emit, "Position readings are currently unavailable.")
		return nil
	}
	select {
	case reader.slots <- struct{}{}:
		defer func() { <-reader.slots }()
	default:
		readingError(emit, "The position reader is busy. Try again shortly.")
		return nil
	}
	var scene struct {
		Facts json.RawMessage
		PNG   string
	}
	rejected := false
	err := reader.scenes.Follow(ctx, study.Command{Kind: "scene", Body: cmd.Body}, func(e study.Event) error {
		switch e.Type {
		case "scene":
			return json.Unmarshal(e.Data, &scene)
		case "invalid", "error":
			rejected = true
			emit(e)
		}
		return nil
	})
	if err != nil || rejected {
		return err
	}
	if len(scene.Facts) == 0 || scene.PNG == "" {
		readingError(emit, "Could not prepare the chessboard.")
		return nil
	}
	if !reader.allow() {
		readingError(emit, "The position reader is busy. Try again in a minute.")
		return nil
	}
	text, err := reader.describe(ctx, scene.Facts, scene.PNG)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		readingError(emit, "The vision model could not finish this reading. Please retry.")
		return nil
	}
	data, _ := json.Marshal(map[string]string{"text": text, "model": reader.model})
	emit(study.Event{Type: "reading", Data: data})
	emit(study.Event{Type: "done"})
	return nil
}

func (reader *PositionReader) describe(ctx context.Context, facts json.RawMessage, png string) (string, error) {
	content := []map[string]string{
		{"type": "input_text", "text": string(facts)},
		{"type": "input_image", "image_url": "data:image/png;base64," + png, "detail": "high"},
	}
	body, err := json.Marshal(map[string]any{"model": reader.model, "instructions": readingInstructions,
		"input": []any{map[string]any{"role": "user", "content": content}}, "store": false, "max_output_tokens": 400})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+reader.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := reader.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("model HTTP %d", resp.StatusCode)
	}
	var output struct {
		Status string
		Output []struct {
			Type    string
			Content []struct{ Type, Text string }
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&output); err != nil {
		return "", err
	}
	if output.Status == "completed" {
		for _, item := range output.Output {
			if item.Type != "message" {
				continue
			}
			for _, part := range item.Content {
				if text := strings.TrimSpace(part.Text); part.Type == "output_text" && text != "" {
					return text, nil
				}
			}
		}
	}
	return "", fmt.Errorf("no completed position reading")
}

func (*PositionReader) Reset(context.Context) error { return nil }
