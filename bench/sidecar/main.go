// Compare identical depth-10 searches from Go directly and through Chess Flix's worker transport.
// Run from the server repository with STOCKFISH_PATH and CHESS_PYTHON set.
package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/TobiahRex/chess-flix-server/internal/adapter"
	"github.com/TobiahRex/chess-flix-server/internal/study"
)

type result struct {
	Nodes int
	Best  string
}
type native struct {
	input  io.WriteCloser
	output *bufio.Scanner
	cmd    *exec.Cmd
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func (n *native) send(s string) { _, err := fmt.Fprintln(n.input, s); must(err) }
func (n *native) until(target string) {
	for n.output.Scan() {
		if n.output.Text() == target {
			return
		}
	}
	panic("missing UCI response: " + target)
}
func startNative(ctx context.Context, path string) *native {
	cmd := exec.CommandContext(ctx, path)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	must(err)
	out, err := cmd.StdoutPipe()
	must(err)
	must(cmd.Start())
	n := &native{in, bufio.NewScanner(out), cmd}
	n.send("uci")
	n.until("uciok")
	n.send("setoption name Threads value 1")
	n.send("setoption name Hash value 128")
	n.send("ucinewgame")
	n.send("isready")
	n.until("readyok")
	return n
}
func (n *native) search(fen string) result {
	n.send("position fen " + fen)
	n.send("go depth 10")
	var r result
	for n.output.Scan() {
		fields := strings.Fields(n.output.Text())
		if len(fields) < 2 {
			continue
		}
		if fields[0] == "bestmove" {
			r.Best = fields[1]
			return r
		}
		for i := 1; i < len(fields)-1; i++ {
			if fields[i] == "nodes" {
				v, err := strconv.Atoi(fields[i+1])
				must(err)
				r.Nodes = v
			}
		}
	}
	panic("missing bestmove")
}
func (n *native) close() { n.send("quit"); n.input.Close(); must(n.cmd.Wait()) }

func main() {
	rounds := flag.Int("rounds", 6, "fresh engine sessions per path")
	flag.Parse()
	positions, err := os.ReadFile("bench/sidecar/positions.txt")
	must(err)
	fens := strings.Split(strings.TrimSpace(string(positions)), "\n")
	python := os.Getenv("CHESS_PYTHON")
	if python == "" {
		python = ".venv/bin/python"
	}
	fish := os.Getenv("STOCKFISH_PATH")
	if fish == "" {
		fish, err = exec.LookPath("stockfish")
		must(err)
	}
	must(os.Setenv("STOCKFISH_THREADS", "1"))
	must(os.Setenv("STOCKFISH_HASH_MB", "128"))
	must(os.Setenv("STOCKFISH_PATH", fish))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	writer := csv.NewWriter(os.Stdout)
	must(writer.Write([]string{"round", "route", "position", "ms", "nodes", "best"}))
	routes := []string{"direct", "search", "full"}
	for round := 0; round < *rounds; round++ {
		for j := range routes {
			route := routes[(j+round)%len(routes)]
			start := time.Now()
			var direct *native
			var worker *adapter.Engine
			if route == "direct" {
				direct = startNative(ctx, fish)
			} else {
				worker = adapter.NewEngine(python, "bench/sidecar/probe.py")
			}
			for i, fen := range fens {
				if i > 0 {
					start = time.Now()
				}
				var res result
				if direct != nil {
					res = direct.search(fen)
				} else {
					body, _ := json.Marshal(map[string]string{"fen": fen})
					must(worker.Run(ctx, study.Command{Kind: route, Body: body}, func(e study.Event) {
						if e.Type == "position" {
							must(json.Unmarshal(e.Data, &res))
						}
					}))
				}
				ms := float64(time.Since(start).Microseconds()) / 1000
				if res.Nodes == 0 || res.Best == "" {
					panic("missing measured result")
				}
				must(writer.Write([]string{strconv.Itoa(round), route, strconv.Itoa(i), fmt.Sprintf("%.3f", ms), strconv.Itoa(res.Nodes), res.Best}))
			}
			if worker != nil {
				for i := 0; i < 25; i++ {
					start = time.Now()
					must(worker.Run(ctx, study.Command{Kind: "echo", Body: json.RawMessage(`{}`)}, func(study.Event) {}))
					must(writer.Write([]string{strconv.Itoa(round), "echo", "-", fmt.Sprintf("%.3f", float64(time.Since(start).Microseconds())/1000), "0", ""}))
				}
				must(worker.Reset(ctx))
			} else {
				direct.close()
			}
			writer.Flush()
			must(writer.Error())
		}
	}
}
