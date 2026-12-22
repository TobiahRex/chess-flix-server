FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /chessflix ./cmd/chessflix

FROM python:3.11-slim
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1 STOCKFISH_PATH=/usr/games/stockfish STOCKFISH_HASH_MB=128 STOCKFISH_THREADS=2 PORT=10000
WORKDIR /app
RUN apt-get update && apt-get install -y --no-install-recommends stockfish ca-certificates && rm -rf /var/lib/apt/lists/*
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY chessflix ./chessflix
COPY --from=build /chessflix /usr/local/bin/chessflix
EXPOSE 10000
CMD ["chessflix"]
