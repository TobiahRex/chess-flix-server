// Package study coordinates replayable analysis events independently of transport and engine.
package study

import (
	"container/list"
	"context"
	"encoding/json"
	"errors"
	"sync"
)

type Event struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`
}

type Command struct {
	Kind string          `json:"kind"`
	Body json.RawMessage `json:"body"`
}

type Engine interface {
	Run(context.Context, Command, func(Event)) error
	Reset(context.Context) error
}

type run struct {
	events    []Event
	notify    chan struct{}
	listeners int
	finished  bool
	cancel    context.CancelFunc
	bytes     int
	entry     *list.Element
}

type Service struct {
	mu     sync.Mutex
	engine Engine
	runs   map[string]*run
	recent list.List
	bytes  int
	limit  int
}

func New(engine Engine, cacheBytes int) *Service {
	return &Service{engine: engine, limit: cacheBytes, runs: make(map[string]*run)}
}

// Follow replays completed events before waiting for new ones. Concurrent callers share a search.
func (s *Service) Follow(ctx context.Context, cmd Command, receive func(Event) error) error {
	key := cmd.Kind + string(cmd.Body)
	s.mu.Lock()
	r := s.runs[key]
	if r == nil {
		work, cancel := context.WithCancel(context.Background())
		r = &run{notify: make(chan struct{}), cancel: cancel}
		s.runs[key] = r
		go s.execute(work, key, r, cmd)
	} else if r.entry != nil {
		s.recent.MoveToFront(r.entry)
	}
	r.listeners++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		r.listeners--
		if r.listeners == 0 && !r.finished {
			if s.runs[key] == r {
				delete(s.runs, key)
			}
			r.cancel()
		}
	}()
	for index := 0; ; {
		s.mu.Lock()
		events := r.events[index:]
		finished, changed := r.finished, r.notify
		s.mu.Unlock()
		for _, event := range events {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := receive(event); err != nil {
				return err
			}
			index++
		}
		if finished {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}

func (s *Service) execute(ctx context.Context, key string, r *run, cmd Command) {
	defer r.cancel()
	terminal := false
	emit := func(event Event) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if terminal {
			return
		}
		r.events = append(r.events, event)
		r.bytes += len(event.Data) + 64
		terminal = event.Type == "done" || event.Type == "error" || event.Type == "invalid"
		if terminal {
			r.finished = true
			if s.runs[key] == r {
				s.finish(key, r, event.Type == "done")
			}
		}
		close(r.notify)
		r.notify = make(chan struct{})
	}
	err := s.engine.Run(ctx, cmd, emit)
	if !terminal {
		msg := "The chess engine stopped. Please retry."
		if errors.Is(err, context.Canceled) {
			msg = "Study canceled."
		}
		payload, _ := json.Marshal(msg)
		emit(Event{Type: "error", Data: payload})
	}
}

// finish runs under the service lock. Only successful searches can be replayed.
func (s *Service) finish(key string, r *run, success bool) {
	r.bytes += len(key)
	if !success || r.bytes > s.limit {
		delete(s.runs, key)
		return
	}
	r.entry = s.recent.PushFront(key)
	s.bytes += r.bytes
	for s.bytes > s.limit {
		last := s.recent.Back()
		stale := last.Value.(string)
		s.bytes -= s.runs[stale].bytes
		delete(s.runs, stale)
		s.recent.Remove(last)
	}
}

// Reset waits for the current engine search, then clears results and engine state.
func (s *Service) Reset(ctx context.Context) error {
	if err := s.engine.Reset(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = make(map[string]*run)
	s.recent.Init()
	s.bytes = 0
	return nil
}
