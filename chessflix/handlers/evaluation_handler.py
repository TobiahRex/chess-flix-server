import chess

from services.move_story import narrate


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

    def assessment(self, board):
        terminal = terminal_score(board)
        if terminal:
            return terminal, []
        info = self.engine.analyse(board)[0]
        return engine_score(info), info['pv'][:5]

    def position(self, board):
        score, _ = self.assessment(board)
        return {'evaluation': score['value'], 'score': score, 'radar_features': self.radar.features(board)}

    def game(self, board, moves, after_ply=0):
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

        score, line = self.assessment(board)
        yield 'start', score
        for move in parsed_moves[:after_ply]:
            board.push(move)
        if after_ply and after_ply < len(parsed_moves):
            _, line = self.assessment(board)
        for ply, move in enumerate(parsed_moves[after_ply:], start=after_ply + 1):
            before = board.copy(stack=False)
            preferred = [step.uci() for step in line]
            board.push(move)
            score, line = self.assessment(board)
            title, detail = narrate(before, move, board, line[0] if line else None)
            yield 'ply', {
                'ply': ply, 'evaluation': score['value'], 'score': score, 'radar_features': self.radar.features(board),
                'story': {'title': title, 'detail': detail, 'preferred': preferred,
                          'reply': [step.uci() for step in line]},
            }

    def candidates(self, board, count):
        if board.is_game_over():
            return []
        return [info['pv'][0].uci() for info in self.engine.analyse(board, count)]

    def variation(self, board, first, length):
        position = board.copy()
        move = position.parse_uci(first)
        moves, scores, features = [], [], []
        for _ in range(length):
            position.push(move)
            moves.append(move.uci())
            score, line = self.assessment(position)
            scores.append(score)
            features.append(self.radar.features(position))
            if not line:
                break
            move = line[0]
            yield 'checkpoint', None
        yield 'line', {
            'startingPosition': board.fen(), 'moves': moves, 'scores': scores,
            'evaluations': [score['value'] for score in scores], 'radar_features': features,
        }
