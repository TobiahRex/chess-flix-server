import unittest
from pathlib import Path

import chess

from handlers.evaluation_handler import EvaluationHandler
from services.radar_service import RadarService
from services.stockfish_service import StockfishService
from worker import analyze


class AnalysisTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.engine = StockfishService()
        cls.handler = EvaluationHandler(cls.engine, RadarService.from_file(
            Path(__file__).resolve().parents[1] / 'chessflix/services/radar_reference.json'))

    @classmethod
    def tearDownClass(cls):
        cls.engine.reset()

    def events(self, kind, **body):
        return list(analyze(self.handler, kind, body))

    def test_terminal_and_short_variations(self):
        fen = '7k/8/5KQ1/8/8/8/8/8 w - - 0 1'
        lines = self.events('previews', fen=fen, previewCount=2, depth=4)
        self.assertEqual(len({line['moves'][0] for _, line in lines}), 2)
        for kind, line in lines:
            self.assertEqual(kind, 'line')
            board = chess.Board(fen)
            for move in line['moves']:
                board.push_uci(move)
            self.assertEqual(len(line['moves']), len(line['radar_features']))
            self.assertEqual(len(line['scores']), len(line['moves']))
            self.assertTrue(board.is_game_over() or len(line['moves']) == 4)
        self.assertTrue(any(line['scores'][-1] == {'type': 'mate', 'value': 0, 'winner': 'white'} for _, line in lines))

    def test_checkmate_and_stalemate(self):
        for fen, score in [('7k/6Q1/5K2/8/8/8/8/8 b - - 0 1', {'type': 'mate', 'value': 0, 'winner': 'white'}),
                           ('7k/5Q2/5K2/8/8/8/8/8 b - - 0 1', {'type': 'cp', 'value': 0})]:
            self.assertEqual(self.events('position', fen=fen)[0][1]['score'], score)
            self.assertEqual(self.events('previews', fen=fen, previewCount=6, depth=40), [])

    def test_game_alignment(self):
        events = self.events('game', fen=chess.STARTING_FEN, moves=['f2f3', 'e7e5', 'g2g4', 'd8h4'])
        self.assertEqual([kind for kind, _ in events], ['start'] + ['ply'] * 4)
        self.assertEqual(events[-1][1]['score'], {'type': 'mate', 'value': 0, 'winner': 'black'})
        for _, position in events[1:]:
            self.assertEqual(len(position['radar_features']), 12)
            for feature in position['radar_features'].values():
                self.assertTrue(all(0 <= feature[key] <= 10 for key in ('white_score', 'black_score')))

    def test_reject_invalid_line_before_search(self):
        for move in ('0000', 'e2e5'):
            with self.assertRaisesRegex(ValueError, 'ply 1'):
                self.events('game', fen=chess.STARTING_FEN, moves=[move])
