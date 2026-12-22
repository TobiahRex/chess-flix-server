package adapter

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TobiahRex/chess-flix-server/internal/study"
)

type fakeSearch struct {
	running atomic.Int32
	both    chan struct{}
}

func (f *fakeSearch) Reset(context.Context) error { return nil }
func (f *fakeSearch) Run(ctx context.Context, cmd study.Command, emit func(study.Event)) error {
	if cmd.Kind == "candidates" {
		emit(study.Event{Type: "candidates", Data: json.RawMessage(`{"startingPosition":"test","moves":["e2e4","d2d4","c2c4"]}`)})
		emit(study.Event{Type: "done"})
		return nil
	}
	var order struct{ First string }
	json.Unmarshal(cmd.Body, &order)
	if f.running.Add(1) == 2 {
		close(f.both)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.both:
	}
	data, _ := json.Marshal(order.First)
	emit(study.Event{Type: "line", Data: data})
	emit(study.Event{Type: "done"})
	return nil
}

func TestParallelLinesKeepRootRanking(t *testing.T) {
	worker := &fakeSearch{both: make(chan struct{}, 1)}
	pool := NewPool(worker, worker)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var got []string
	err := pool.Run(ctx, study.Command{Kind: "previews", Body: json.RawMessage(`{"progressive":true,"depth":3}`)}, func(e study.Event) {
		if e.Type == "line" {
			var move string
			json.Unmarshal(e.Data, &move)
			got = append(got, move)
		} else {
			got = append(got, e.Type)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"candidates", "e2e4", "d2d4", "c2c4", "done"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatal(got)
		}
	}
}
