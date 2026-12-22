package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/TobiahRex/chess-flix-server/internal/study"
)

// Pool leases a whole engine for a job. Each candidate continuation is independent
// once one MultiPV search has established the ranked root moves.
type Pool struct {
	workers   []study.Engine
	available chan study.Engine
}

func NewPool(workers ...study.Engine) *Pool {
	p := &Pool{workers: workers, available: make(chan study.Engine, len(workers))}
	for _, w := range workers {
		p.available <- w
	}
	return p
}
func (p *Pool) runOne(ctx context.Context, cmd study.Command, emit func(study.Event)) error {
	select {
	case worker := <-p.available:
		defer func() { p.available <- worker }()
		return worker.Run(ctx, cmd, emit)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Pool) Run(ctx context.Context, cmd study.Command, emit func(study.Event)) error {
	if cmd.Kind != "previews" || len(p.workers) == 1 {
		return p.runOne(ctx, cmd, emit)
	}
	var options struct {
		Depth       json.RawMessage
		Progressive bool
	}
	if err := json.Unmarshal(cmd.Body, &options); err != nil {
		return err
	}
	var roots struct {
		StartingPosition string
		Moves            []string
	}
	found := false
	var decodeErr error
	err := p.runOne(ctx, study.Command{Kind: "candidates", Body: cmd.Body}, func(event study.Event) {
		switch event.Type {
		case "candidates":
			found = true
			decodeErr = json.Unmarshal(event.Data, &roots)
			if options.Progressive {
				emit(event)
			}
		case "invalid", "error":
			emit(event)
		}
	})
	if err != nil {
		return err
	}
	if decodeErr != nil {
		return decodeErr
	}
	if !found {
		return nil
	}

	type ranked struct {
		index int
		event study.Event
		err   error
	}
	work, cancel := context.WithCancel(ctx)
	results := make(chan ranked, len(roots.Moves))
	var group sync.WaitGroup
	defer func() { cancel(); group.Wait() }()
	ranks := make(chan int, len(roots.Moves))
	for rank := range roots.Moves {
		ranks <- rank
	}
	close(ranks)
	for range min(len(p.workers), len(roots.Moves)) {
		group.Add(1)
		go func() {
			defer group.Done()
			for rank := range ranks {
				if work.Err() != nil {
					return
				}
				body, _ := json.Marshal(map[string]any{"fen": roots.StartingPosition, "depth": options.Depth, "first": roots.Moves[rank]})
				item := ranked{index: rank}
				item.err = p.runOne(work, study.Command{Kind: "variation", Body: body}, func(e study.Event) {
					if e.Type != "done" {
						item.event = e
					}
				})
				results <- item
			}
		}()
	}
	ordered := make([]study.Event, len(roots.Moves))
	next := 0
	for range roots.Moves {
		var item ranked
		select {
		case item = <-results:
		case <-ctx.Done():
			return ctx.Err()
		}
		if item.err != nil {
			return item.err
		}
		if item.event.Type == "invalid" || item.event.Type == "error" {
			emit(item.event)
			return nil
		}
		if item.event.Type != "line" {
			return errors.New("missing candidate line")
		}
		ordered[item.index] = item.event
		for next < len(ordered) && ordered[next].Type != "" {
			emit(ordered[next])
			next++
		}
	}
	emit(study.Event{Type: "done"})
	return nil
}

func (p *Pool) Reset(ctx context.Context) error {
	for _, worker := range p.workers {
		if err := worker.Reset(ctx); err != nil {
			return err
		}
	}
	return nil
}
