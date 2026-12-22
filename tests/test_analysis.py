import base64
import struct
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
        return [(event, data) for event, data in analyze(self.handler, kind, body) if event != "checkpoint"]

    def test_vision_scene_pairs_the_diagram_with_the_exact_selected_position(self):
        moves = ['f2f3', 'e7e5', 'g2g4']
        def scene(line):
            [(kind, data)] = self.events('scene', fen=chess.STARTING_FEN, moves=line)
            self.assertEqual(kind, 'scene')
            png = base64.b64decode(data['png'], validate=True)
            self.assertEqual(png[:8], bytes.fromhex('89504e470d0a1a0a'))
            self.assertEqual(struct.unpack('>II', png[16:24]), (512, 512))
            return data['facts'], png
        threat, first = scene(moves)
        self.assertEqual(threat['turn'], 'Black')
        self.assertFalse(threat['in_check'])
        self.assertEqual(threat['open_checking_line_after_possible_move']['piece'], 'queen')
        mate, second = scene(moves + ['d8h4'])
        self.assertNotEqual(first, second)
        self.assertEqual(mate['outcome'], '0-1 (CHECKMATE)')
        self.assertNotIn('possible_line', mate)
        with self.assertRaises(ValueError):
            scene(['e2e5'])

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

    def test_resume_game_preserves_history_and_original_ply_numbers(self):
        moves = ['g1f3', 'g8f6', 'f3g1', 'f6g8'] * 4
        full = self.events('game', fen=chess.STARTING_FEN, moves=moves)
        resumed = self.events('game', fen=chess.STARTING_FEN, moves=moves, afterPly=14)
        self.assertEqual(resumed, [full[0], *full[-2:]])
        self.assertEqual([item['ply'] for _, item in resumed[1:]], [15, 16])
        self.assertEqual(resumed[-1][1]['story']['reply'], [])
        with self.assertRaisesRegex(ValueError, 'afterPly'):
            self.events('game', fen=chess.STARTING_FEN, moves=moves, afterPly=17)

    def test_story_and_engine_evidence_share_the_correct_root(self):
        board = chess.Board()
        moves = ['f2f3', 'e7e5', 'g2g4', 'd8h4']
        events = self.events('game', fen=board.fen(), moves=moves)
        for uci, (_, item) in zip(moves, events[1:]):
            preferred = board.copy()
            for step in item['story']['preferred']:
                preferred.push_uci(step)
            board.push_uci(uci)
            reply = board.copy()
            for step in item['story']['reply']:
                reply.push_uci(step)
        self.assertIn('checkmate in one move with the queen', events[3][1]['story']['detail'])
        self.assertEqual(events[3][1]['story']['reply'][0], 'd8h4')
        self.assertEqual(events[4][1]['story']['reply'], [])

    def test_repetition_history_is_part_of_the_search_key(self):
        board = chess.Board()
        for move in ['g1f3', 'g8f6', 'f3g1', 'f6g8']:
            board.push_uci(move)
        self.engine.analyse(board)
        misses = self.engine._cached.cache_info().misses
        self.engine.analyse(chess.Board(board.fen()))
        self.assertEqual(self.engine._cached.cache_info().misses, misses + 1)
        self.engine.analyse(board)
        self.assertEqual(self.engine._cached.cache_info().misses, misses + 1)
