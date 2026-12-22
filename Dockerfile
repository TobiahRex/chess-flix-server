FROM python:3.11-slim

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONPATH=/app/chessflix \
    STOCKFISH_PATH=/usr/games/stockfish \
    STOCKFISH_HASH_MB=128 \
    STOCKFISH_THREADS=2

WORKDIR /app

RUN apt-get update \
    && apt-get install -y --no-install-recommends stockfish \
    && rm -rf /var/lib/apt/lists/*

COPY requirements.txt ./requirements.txt
RUN pip install --no-cache-dir -r requirements.txt

COPY chessflix ./chessflix
COPY trained_stats_MagnusCarlsen_1000_2023-06-26.json ./trained_stats_MagnusCarlsen_1000_2023-06-26.json

EXPOSE 10000
CMD ["sh", "-c", "exec gunicorn --bind 0.0.0.0:${PORT:-10000} --workers 1 --threads 4 --timeout 180 server:app"]
