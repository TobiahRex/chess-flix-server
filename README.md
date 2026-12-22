# Chess Flix analysis service

Go accepts a study command, shares identical active searches, and publishes ordered events to subscribers. The engine port runs a warm Python chess-rules adapter and native Stockfish at search depth 10. The requested preview depth is the maximum line length in half-moves. Each completed study is reusable in a 16 MiB in-memory cache. A disconnect cancels the work when its last subscriber leaves. Restarting the service clears the cache.

## Run locally

Install Go 1.23 or newer, Python 3.11, and Stockfish. From this repository run:

```sh
uv venv --python 3.11
uv pip install -r requirements.txt
CHESS_PYTHON=.venv/bin/python go run ./cmd/chessflix
```

The default port is 5001. Set `STOCKFISH_PATH`, `STOCKFISH_HASH_MB`, `STOCKFISH_THREADS`, `PORT`, or comma-separated `CHESS_FLIX_ORIGINS` for a deployment. The Dockerfile builds the Go binary and installs the engine.

## API

`POST /eval/position` accepts a FEN. `POST /eval/game` also takes ordered UCI moves. `POST /eval/previews` takes `previewCount` (1–6) and `depth` (1–40). JSON clients receive the completed result. Send `Accept: application/x-ndjson` to receive individual events. A game emits `start`, then one `ply` per move. A standalone evaluation emits `position`. Candidate analysis emits one `line` per completed variation. Every successful stream ends with `done`. Failures emit `invalid` or `error`.

Scores are from White’s perspective. Centipawn scores use `type: cp`. A mate score includes the winner and signed distance, with zero indicating checkmate on the board. The twelve radar features are normalized position heuristics. Their reference statistics were computed from 984 standard games in a 1,000-game archive sample.

Clients with an evaluated game prefix can pass its length as `afterPly` with the full move history. The game response includes the starting score and only the remaining evaluations. Each streamed ply carries its original one-based move index. The engine still sees the full repetition history.

Run `go test -race ./...` for the reactive coordinator and `PYTHONPATH=chessflix .venv/bin/python -m unittest discover -s tests` for the real-engine cases. Offline calibration and plotting use `requirements-plot.txt` and the module `services.radar_training` with `PYTHONPATH=chessflix`.

## Search latency and worker sizing

Set `CHESS_WORKERS` to the maximum number of independent searches the Go service can run at once. Each worker has its own Python adapter, native Stockfish process, hash table and search threads. The default is one worker. For two CPU cores, one configuration to measure is `CHESS_WORKERS=2 STOCKFISH_THREADS=1 STOCKFISH_HASH_MB=64`. Go dispatches independent candidate lines in rank order and returns the results in their original order.

A streaming preview request can set `progressive: true` to receive a `candidates` event with the ranked legal first moves as soon as the initial search completes. The `line` events follow with full continuations and scores. A game's `ply` event includes a plain-language `story`, the preferred continuation before the move, and the reply line afterward. These use the principal variations already computed for the scores. The JSON game result includes the same information in `stories`, aligned by ply.

The service warms the opening position on startup. Each worker caches 1,024 recent search results, keyed by root position, reversible history and number of lines. Disconnecting a client releases its subscription. When the last subscriber leaves, a running worker can stop at a ply boundary and keep its loaded engine for the next study. A stuck canceled worker has a three-second grace period before it is terminated.

Run `go run ./bench/sidecar > samples.csv` from the repository root to compare the Go UCI path, Python engine adapter, and full position evaluator on the installed Stockfish. The benchmark sets one engine thread and a 128 MiB hash per run, alternates launch order, and records elapsed time, best move and node count. Position zero includes process startup. Subsequent positions use the warm process.

### Vision position readings

`POST /position-reading` accepts a starting FEN and the UCI moves up to the selected board. The worker verifies the line and renders a 512-pixel board PNG. The Go adapter sends the diagram and verified position facts to the OpenAI Responses API. Set `CHESS_VISION_API_KEY` on the API service; `CHESS_VISION_MODEL` defaults to `gpt-4.1-mini`. Only the board and chess facts leave the service. Concurrent identical readings share a request and completed readings are cached in memory.
