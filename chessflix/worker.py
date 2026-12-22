"""Stockfish adapter for the Go study service. One JSON command yields ordered events."""
import json
from pathlib import Path
import sys
import traceback

import chess

from handlers.evaluation_handler import EvaluationHandler
from services.radar_service import RadarService
from services.stockfish_service import StockfishService


def option(data, name, maximum):
    value = data.get(name)
    if isinstance(value, str) and value.isascii() and value.isdecimal():
        value = int(value)
    if type(value) is not int or not 1 <= value <= maximum:
        raise ValueError(f'{name} must be a whole number from 1 to {maximum}.')
    return value


def analyze(handler, kind, data):
    fen = data.get('fen')
    if not isinstance(fen, str):
        raise ValueError('Provide a chess position in FEN format.')
    board = chess.Board(fen)
    if not board.is_valid():
        raise ValueError('The FEN describes an invalid chess position.')
    if kind == 'position':
        yield 'position', handler.position(board)
    elif kind == 'scene':
        from services.scene import reading_scene
        yield 'scene', reading_scene(handler, board, data.get('moves', []))
    elif kind == 'game':
        moves = data.get('moves')
        if not isinstance(moves, list) or not all(isinstance(move, str) for move in moves):
            raise ValueError('Provide a list of UCI moves.')
        after_ply = data.get('afterPly', 0)
        if type(after_ply) is not int or not 0 <= after_ply <= len(moves):
            raise ValueError('afterPly must be a whole number within the move history.')
        yield from handler.game(board, moves, after_ply)
    elif kind in ('previews', 'candidates'):
        length = option(data, 'depth', 40)
        moves = handler.candidates(board, option(data, 'previewCount', 6))
        if kind == 'candidates' or data.get('progressive') is True:
            yield 'candidates', {'startingPosition': board.fen(), 'moves': moves}
        if kind == 'previews':
            for first in moves:
                yield from handler.variation(board, first, length)
    elif kind == 'variation':
        yield from handler.variation(board, data['first'], option(data, 'depth', 40))
    else:
        raise ValueError('Unknown study type.')


def emit(kind, data=None):
    print(json.dumps({'type': kind, 'data': data}, separators=(',', ':')), flush=True)


def main():
    engine = StockfishService()
    radar = RadarService.from_file(Path(__file__).parent / 'services' / 'radar_reference.json')
    handler = EvaluationHandler(engine, radar)
    try:
        for line in sys.stdin:
            try:
                command = json.loads(line)
                for kind, data in analyze(handler, command['kind'], command['body']):
                    if kind != 'checkpoint':
                        emit(kind, data)
                    if command.get('cooperative'):
                        emit('checkpoint')
                        if sys.stdin.readline().strip() != 'continue':
                            break
                emit('done')
            except ValueError as error:
                emit('invalid', str(error))
            except Exception:
                traceback.print_exc(file=sys.stderr)
                emit('error', 'The analysis service is unavailable. Please try again.')
    finally:
        engine.reset()


if __name__ == '__main__':
    main()
