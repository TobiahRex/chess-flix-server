"""Benchmark adapter. Use the production Stockfish client and position evaluator."""
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'chessflix'))
import chess
from handlers.evaluation_handler import EvaluationHandler
from services.radar_service import RadarService
from services.stockfish_service import StockfishService


class MeasuredEngine(StockfishService):
    def analyse(self, board, lines=1):
        result = super().analyse(board, lines)
        self.info = result[0]
        return result


engine = MeasuredEngine()
radar = RadarService.from_file(Path(__file__).resolve().parents[2] / 'chessflix/services/radar_reference.json')
handler = EvaluationHandler(engine, radar)
try:
    for line in sys.stdin:
        command = json.loads(line)
        data = {}
        if command['kind'] != 'echo':
            board = chess.Board(command['body']['fen'])
            if command['kind'] == 'full':
                data = handler.position(board)
            else:
                engine.analyse(board)
            data.update(nodes=engine.info['nodes'], best=engine.info['pv'][0].uci())
        print(json.dumps({'type': 'position', 'data': data}), flush=True)
        print('{"type":"done"}', flush=True)
finally:
    engine.reset()
