import chess
import chess.engine


def terminal_score(board):
    outcome = board.outcome()
    if outcome is None:
        return None
    if outcome.winner is None:
        return {'type': 'cp', 'value': 0}
    return {'type': 'mate', 'value': 0, 'winner': 'white' if outcome.winner else 'black'}


def engine_score(info):
    score = info['score'].white()
    if score.is_mate():
        distance = score.mate()
        return {'type': 'mate', 'value': distance, 'winner': 'white' if score > chess.engine.Cp(0) else 'black'}
    return {'type': 'cp', 'value': score.score()}


class EvaluationHandler:
    def __init__(self, engine, radar):
        self.engine = engine
        self.radar = radar

    def position(self, board):
        score = terminal_score(board) or engine_score(self.engine.analyse(board)[0])
        return {'evaluation': score['value'], 'score': score, 'radar_features': self.radar.features(board)}

    def game(self, board, moves):
        # Validate the whole line before scheduling engine work.
        validation_board = board.copy()
        parsed_moves = []
        for move in moves:
            try:
                parsed = validation_board.parse_uci(move)
                if not parsed:
                    raise ValueError('Null move')
                validation_board.push(parsed)
            except (ValueError, TypeError, AttributeError) as exc:
                raise chess.InvalidMoveError(f'Illegal move at ply {len(parsed_moves) + 1}.') from exc
            parsed_moves.append(parsed)
        initial_score = terminal_score(board) or engine_score(self.engine.analyse(board)[0])
        results = []
        for move in parsed_moves:
            board.push(move)
            results.append(self.position(board))
        return {
            'initialScore': initial_score,
            'evaluations': [item['evaluation'] for item in results],
            'scores': [item['score'] for item in results],
            'radar_features': [item['radar_features'] for item in results],
        }

    def previews(self, board, count, length):
        if board.is_game_over():
            return []
        lines = []
        for candidate in self.engine.analyse(board, count):
            position = board.copy()
            move = candidate['pv'][0]
            moves, scores, features = [], [], []
            for _ in range(length):
                moves.append(move.uci())
                position.push(move)
                score = terminal_score(position)
                info = None
                if score is None:
                    info = self.engine.analyse(position)[0]
                    score = engine_score(info)
                scores.append(score)
                features.append(self.radar.features(position))
                if info is None:
                    break
                move = info['pv'][0]
            lines.append({
                'startingPosition': board.fen(), 'moves': moves, 'scores': scores,
                'evaluations': [score['value'] for score in scores], 'radar_features': features,
            })
        return lines
