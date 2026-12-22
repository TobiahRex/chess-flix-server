package study

import "encoding/json"

// Project the same event sequence into the original JSON API for non-streaming clients.
type Projection struct {
	Initial     json.RawMessage
	Position    json.RawMessage
	Scores      []json.RawMessage
	Evaluations []int
	Features    []json.RawMessage
	Stories     []json.RawMessage
	Lines       []json.RawMessage
}

func NewProjection() *Projection {
	return &Projection{Scores: []json.RawMessage{}, Evaluations: []int{}, Features: []json.RawMessage{}, Stories: []json.RawMessage{}, Lines: []json.RawMessage{}}
}
func (p *Projection) Apply(e Event) error {
	switch e.Type {
	case "start":
		p.Initial = e.Data
	case "position":
		p.Position = e.Data
	case "line":
		p.Lines = append(p.Lines, e.Data)
	case "ply":
		var move struct {
			Story      json.RawMessage
			Score      json.RawMessage
			Evaluation int
			Features   json.RawMessage `json:"radar_features"`
		}
		if err := json.Unmarshal(e.Data, &move); err != nil {
			return err
		}
		p.Scores = append(p.Scores, move.Score)
		p.Evaluations = append(p.Evaluations, move.Evaluation)
		p.Features = append(p.Features, move.Features)
		p.Stories = append(p.Stories, move.Story)
	}
	return nil
}
func (p *Projection) Result(kind string) any {
	switch kind {
	case "position":
		return p.Position
	case "previews":
		return p.Lines
	}
	return map[string]any{"initialScore": p.Initial, "scores": p.Scores, "evaluations": p.Evaluations, "radar_features": p.Features, "stories": p.Stories}
}
