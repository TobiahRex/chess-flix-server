import atexit
import os
import shutil
from threading import Lock

import chess.engine


class StockfishService:
    """Share one UCI process per worker. Every search supplies its own board."""

    def __init__(self):
        self.path = os.environ.get('STOCKFISH_PATH') or shutil.which('stockfish') or '/usr/games/stockfish'
        self.options = {
            'Hash': int(os.environ.get('STOCKFISH_HASH_MB', '128')),
            'Threads': int(os.environ.get('STOCKFISH_THREADS', '2')),
        }
        self.engine = None
        self.lock = Lock()
        atexit.register(self.reset)

    def analyse(self, board, lines=1):
        with self.lock:
            for attempt in range(2):
                if self.engine is None:
                    self.engine = chess.engine.SimpleEngine.popen_uci(self.path)
                    self.engine.configure(self.options)
                try:
                    return self.engine.analyse(board, chess.engine.Limit(depth=10), multipv=lines)
                except chess.engine.EngineTerminatedError:
                    self.engine.close()
                    self.engine = None
                    if attempt:
                        raise

    def reset(self):
        with self.lock:
            if self.engine:
                self.engine.close()
                self.engine = None
