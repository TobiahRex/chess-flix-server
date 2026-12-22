import concurrent.futures
import unittest

import chess

from server import app, engine


class AnalysisTests(unittest.TestCase):
    @classmethod
    def tearDownClass(cls):
        engine.reset()

    def post(self, route, **data):
        return app.test_client().post('/eval/' + route, json=data)

    def test_terminal_and_short_variations(self):
        fen = '7k/8/5KQ1/8/8/8/8/8 w - - 0 1'
        lines = self.post('previews', fen=fen, previewCount=2, depth=4).get_json()
        self.assertEqual(len({line['moves'][0] for line in lines}), 2)
        for line in lines:
            board = chess.Board(fen)
            for move in line['moves']:
                board.push_uci(move)
            self.assertEqual(len(line['moves']), len(line['radar_features']))
            self.assertEqual(len(line['moves']), len(line['scores']))
            self.assertTrue(board.is_game_over() or len(line['moves']) == 4)
        mate = next(line for line in lines if line['scores'][-1]['value'] == 0 and line['scores'][-1]['type'] == 'mate')
        self.assertEqual(mate['scores'][-1]['winner'], 'white')
        board = chess.Board(fen)
        for move in mate['moves']:
            board.push_uci(move)
        self.assertEqual(self.post('previews', fen=board.fen(), previewCount=6, depth=40).json, [])

    def test_game_alignment_and_feature_scale(self):
        scores = self.post('game', fen=chess.STARTING_FEN, moves=['f2f3', 'e7e5', 'g2g4', 'd8h4']).json
        self.assertEqual(scores['scores'][-1], {'type': 'mate', 'value': 0, 'winner': 'black'})
        self.assertEqual(scores['initialScore']['type'], 'cp')
        self.assertEqual(len(scores['evaluations']), 4)
        for position in scores['radar_features']:
            self.assertEqual(len(position), 12)
            for feature in position.values():
                for key in ('white_score', 'black_score'):
                    self.assertTrue(0 <= feature[key] <= 10)

    def test_bad_requests(self):
        for route, data in [('position', {'fen': '8/8/8/8/8/8/8/8 w - - 0 1'}),
                            ('game', {'fen': chess.STARTING_FEN, 'moves': ['e2e5']}),
                            ('game', {'fen': chess.STARTING_FEN, 'moves': ['0000']}),
                            ('previews', {'fen': chess.STARTING_FEN, 'depth': 41, 'previewCount': 3})]:
            with self.subTest(route=route):
                response = self.post(route, **data)
                self.assertEqual(response.status_code, 400)
                self.assertIn('error', response.json)

    def test_concurrent_positions(self):
        fen = '7k/8/5KQ1/8/8/8/8/8 w - - 0 1'
        positions = [fen, chess.Board(fen).mirror().fen()] * 3
        with concurrent.futures.ThreadPoolExecutor(4) as pool:
            responses = list(pool.map(lambda pos: self.post('position', fen=pos), positions))
        for index, response in enumerate(responses):
            self.assertEqual(response.json['score']['winner'], 'black' if index % 2 else 'white')
