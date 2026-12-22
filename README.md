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

Run `go test -race ./...` for the reactive coordinator and `PYTHONPATH=chessflix .venv/bin/python -m unittest discover -s tests` for the real-engine cases. Offline calibration and plotting use `requirements-plot.txt` and the module `services.radar_training` with `PYTHONPATH=chessflix`.
