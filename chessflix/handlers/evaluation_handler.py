import chess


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
        return {'type': 'mate', 'value': distance, 'winner': 'white' if distance > 0 else 'black'}
    return {'type': 'cp', 'value': score.score()}


class EvaluationHandler:
    def __init__(self, engine, radar):
        self.engine = engine
        self.radar = radar

    def score(self, board):
        return terminal_score(board) or engine_score(self.engine.analyse(board)[0])

    def position(self, board):
        score = self.score(board)
        return {'evaluation': score['value'], 'score': score, 'radar_features': self.radar.features(board)}

    def game(self, board, moves):
        validation_board = board.copy()
        parsed_moves = []
        for index, text in enumerate(moves):
            try:
                move = validation_board.parse_uci(text)
                if not move:
                    raise ValueError('Null move')
                validation_board.push(move)
            except ValueError as exc:
                raise ValueError(f'Illegal move at ply {index + 1}.') from exc
            parsed_moves.append(move)

        yield 'start', self.score(board)
        for move in parsed_moves:
            board.push(move)
            yield 'ply', self.position(board)

    def previews(self, board, count, length):
        if board.is_game_over():
            return
        for candidate in self.engine.analyse(board, count):
            position = board.copy()
            move = candidate['pv'][0]
            moves, scores, features = [], [], []
            for _ in range(length):
                moves.append(move.uci())
                position.push(move)
                score = terminal_score(position)
                if score is None:
                    info = self.engine.analyse(position)[0]
                    score = engine_score(info)
                    move = info['pv'][0]
                scores.append(score)
                features.append(self.radar.features(position))
                if position.is_game_over():
                    break
            yield 'line', {
                'startingPosition': board.fen(), 'moves': moves, 'scores': scores,
                'evaluations': [score['value'] for score in scores], 'radar_features': features,
            }
