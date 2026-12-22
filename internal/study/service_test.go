package study

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type workerFunc func(context.Context, Command, func(Event)) error

func (f workerFunc) Run(c context.Context, k Command, emit func(Event)) error { return f(c, k, emit) }
func (f workerFunc) Reset(context.Context) error                              { return nil }

func TestReplayCoalescingAndReset(t *testing.T) {
	var starts atomic.Int32
	wait := make(chan struct{})
	eng := workerFunc(func(ctx context.Context, c Command, emit func(Event)) error {
		starts.Add(1)
		emit(Event{Type: "start", Data: json.RawMessage(`{"type":"cp","value":5}`)})
		select {
		case <-wait:
		case <-ctx.Done():
			return ctx.Err()
		}
		emit(Event{Type: "done"})
		return nil
	})
	s := New(eng, 4096)
	c := Command{Kind: "game", Body: json.RawMessage(`{}`)}
	var group sync.WaitGroup
	ready := make(chan bool, 2)
	follow := func() {
		defer group.Done()
		n := 0
		s.Follow(context.Background(), c, func(e Event) error {
			n++
			if e.Type == "start" {
				ready <- true
			}
			return nil
		})
		if n != 2 {
			t.Errorf("events: %d", n)
		}
	}
	group.Add(2)
	go follow()
	go follow()
	<-ready
	<-ready
	close(wait)
	group.Wait()
	group.Add(1)
	follow()
	<-ready
	if starts.Load() != 1 {
		t.Fatal("expected one execution")
	}
	s.Reset(context.Background())
	group.Add(1)
	follow()
	if starts.Load() != 2 {
		t.Fatal("reset did not invalidate results")
	}
}
func TestCancelFinalListener(t *testing.T) {
	stopped := make(chan struct{})
	began := make(chan struct{})
	s := New(workerFunc(func(ctx context.Context, c Command, emit func(Event)) error {
		close(began)
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	}), 4096)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Follow(ctx, Command{}, func(Event) error { return nil })
	<-began
	cancel()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("engine kept running")
	}
}
func TestFailuresCanRetry(t *testing.T) {
	n := 0
	s := New(workerFunc(func(ctx context.Context, c Command, emit func(Event)) error { n++; return errors.New("offline") }), 4096)
	for i := 0; i < 2; i++ {
		s.Follow(context.Background(), Command{}, func(e Event) error {
			if e.Type != "error" {
				t.Fatal(e)
			}
			return nil
		})
	}
	if n != 2 {
		t.Fatal("cached a failure")
	}
}
