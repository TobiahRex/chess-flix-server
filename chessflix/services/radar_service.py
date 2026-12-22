"""Position heuristics. Each feature is calculated in raw units before normalization."""
import json
from pathlib import Path

import chess

VALUES = {chess.PAWN: 1, chess.KNIGHT: 3, chess.BISHOP: 3, chess.ROOK: 5, chess.QUEEN: 9, chess.KING: 0}
REACH = {chess.PAWN: 3, chess.KNIGHT: 8, chess.BISHOP: 13, chess.ROOK: 14, chess.QUEEN: 27}
CENTER = [chess.D4, chess.E4, chess.D5, chess.E5]


def pawn_structure(board, color):
    pawns = board.pieces(chess.PAWN, color)
    files = [chess.square_file(square) for square in pawns]
    score = 0
    for square, file in zip(pawns, files):
        neighbors = [other for other in pawns if abs(chess.square_file(other) - file) == 1]
        isolated = not neighbors
        doubled = files.count(file) > 1
        # Approximate backward pawns by an unsafe advance with no adjacent pawn behind to support it.
        forward = square + (8 if color else -8)
        unsupported = not any(chess.square_rank(other) <= chess.square_rank(square) if color else chess.square_rank(other) >= chess.square_rank(square) for other in neighbors)
        backward = unsupported and bool(board.attackers(not color, forward) & board.pieces(chess.PAWN, not color))
        score += 10 - 2 * isolated - doubled - backward
    return score


def weighted_control(board, color, squares):
    score = 0
    for square in squares:
        weight = 0.5 if board.is_attacked_by(not color, square) else 1
        for attacker in board.attackers(color, square):
            score += VALUES[board.piece_type_at(attacker)] * weight
    return score


def wing_squares(color, kingside):
    ranks = (0, 1) if color else (6, 7)
    files = range(4, 8) if kingside else range(4)
    return [chess.square(file, rank) for rank in ranks for file in files]


def side_features(board, color):
    enemy = not color
    enemy_squares = chess.SquareSet(board.occupied_co[enemy])
    material = mobility = attacks = threats = forks = checks = captures = activity = 0
    for square in chess.SquareSet(board.occupied_co[color]):
        piece = board.piece_type_at(square)
        value = VALUES[piece]
        reach = board.attacks(square)
        material += value
        if piece in REACH:
            mobility += value * len(reach) / REACH[piece]
        targets = reach & enemy_squares
        if reach:
            activity += value
        if targets:
            captures += value
        if square in board.checkers():
            checks += value
        fork_targets = []
        for target in targets:
            target_value = VALUES[board.piece_type_at(target)]
            defended = board.is_attacked_by(enemy, target)
            if target_value >= value or not defended:
                attacks += target_value
            if piece != chess.KING and target_value > value:
                threats += target_value * (0.5 if defended else 1)
            # The king must answer a check. Count it as the most valuable fork target.
            fork_value = 100 if board.piece_type_at(target) == chess.KING else target_value
            fork_targets.append(fork_value * (0.5 if defended else 1))
        if piece != chess.KING and len(fork_targets) >= 2:
            forks += sorted(fork_targets)[-2]
    occupied_space = sum(board.is_attacked_by(color, square) for square in chess.SQUARES)
    return {
        'material_balance': material, 'piece_mobility': mobility, 'space': occupied_space,
        'pawn_structure_health': pawn_structure(board, color), 'attacked_pieces': attacks,
        'strong_threats': threats, 'forks': forks, 'checks': checks, 'captures': captures,
        'activity': activity, 'central_control': weighted_control(board, color, CENTER),
        'kingside_attack': weighted_control(board, color, wing_squares(enemy, True)),
        'queenside_attack': weighted_control(board, color, wing_squares(enemy, False)),
    }


class RadarService:
    def __init__(self, stats=None):
        self.stats = stats or {}

    @classmethod
    def from_file(cls, path):
        with Path(path).open() as source:
            return cls(json.load(source)['trained_stats'])

    def scale(self, name, raw):
        if not self.stats:
            return raw
        reference = self.stats[name]
        spread = reference['std_dev']
        z = (raw - reference['mean']) / spread if spread else 0
        return round(max(0, min(10, (z + 3) * 10 / 6)), 4)

    def features(self, board):
        sides = {color: side_features(board, color) for color in chess.COLORS}
        for color, side in sides.items():
            other = sides[not color]
            king = board.king(color)
            wing = 'kingside_attack' if chess.square_file(king) >= 4 else 'queenside_attack'
            # Historical references measure enemy pressure around this king (higher = more exposed).
            side['king_safety'] = other[wing] if king in wing_squares(color, wing == 'kingside_attack') else 0
            forcing = 0
            for category in ('checks', 'captures', 'activity'):
                total = side[category] + other[category]
                if total:
                    forcing += side[category] / total
            side['checks_captures_threats'] = forcing
            side['tactical_opps'] = (side['strong_threats'] + side['forks'] + forcing) / 3
        internal = {'checks', 'captures', 'activity', 'forks'}
        return {
            name: {'attribute': name, 'white_score': self.scale(name, sides[chess.WHITE][name]),
                   'black_score': self.scale(name, sides[chess.BLACK][name])}
            for name in sides[chess.WHITE] if name not in internal
        }
