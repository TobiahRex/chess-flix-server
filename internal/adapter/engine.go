package adapter

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/TobiahRex/chess-flix-server/internal/study"
)

// Engine keeps the Python chess rules and Stockfish process warm between studies.
type Engine struct {
	python, script string
	slot           chan struct{}
	cmd            *exec.Cmd
	input          io.WriteCloser
	output         *bufio.Reader
}

func NewEngine(python, script string) *Engine {
	return &Engine{python: python, script: script, slot: make(chan struct{}, 1)}
}

func (e *Engine) start() error {
	cmd := exec.Command(e.python, "-u", e.script)
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return err
	}
	e.cmd, e.input, e.output = cmd, in, bufio.NewReader(out)
	return nil
}

func (e *Engine) stop() {
	if e.cmd == nil {
		return
	}
	e.input.Close()
	syscall.Kill(-e.cmd.Process.Pid, syscall.SIGKILL)
	e.cmd.Wait()
	e.cmd = nil
}
func (e *Engine) Reset(ctx context.Context) error {
	select {
	case e.slot <- struct{}{}:
		defer func() { <-e.slot }()
		e.stop()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *Engine) Run(ctx context.Context, cmd study.Command, emit func(study.Event)) error {
	select {
	case e.slot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-e.slot }()
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.cmd == nil {
		if err := e.start(); err != nil {
			return fmt.Errorf("start worker: %w", err)
		}
	}
	pid := e.cmd.Process.Pid
	// A normal cancellation stops at the next ply and preserves the warm engine.
	// A stuck subprocess is still bounded when no checkpoint arrives.
	stopWatch, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-stopWatch:
			return
		case <-ctx.Done():
		}
		select {
		case <-stopWatch:
		case <-time.After(3 * time.Second):
			syscall.Kill(-pid, syscall.SIGKILL)
		}
	}()
	defer func() { close(stopWatch); <-stopped }()
	message := struct {
		study.Command
		Cooperative bool `json:"cooperative"`
	}{cmd, true}
	if err := json.NewEncoder(e.input).Encode(message); err != nil {
		e.stop()
		return err
	}
	for {
		line, err := e.output.ReadBytes('\n')
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("engine worker: %v", err)
			}
			e.stop()
			return err
		}
		var event study.Event
		if err = json.Unmarshal(line, &event); err != nil {
			e.stop()
			return err
		}
		if event.Type == "checkpoint" {
			instruction := "continue"
			if ctx.Err() != nil {
				instruction = "cancel"
			}
			if _, err := fmt.Fprintln(e.input, instruction); err != nil {
				e.stop()
				return err
			}
			continue
		}
		if ctx.Err() == nil {
			emit(event)
		}
		switch event.Type {
		case "done", "error", "invalid":
			return ctx.Err()
		}
	}
}
