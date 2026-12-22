"""Render the selected position and gather independently checked facts for its narrator."""
import base64

import chess
import chess.svg
from resvg_py import svg_to_bytes

from services.move_story import narrate


def visible_features(board, color):
    king = board.king(color)
    pawns = board.pieces(chess.PAWN, color)
    front_rank = chess.square_rank(king) + (1 if color else -1)
    cover = [chess.square_name(sq) for sq in pawns if chess.square_rank(sq) == front_rank
             and abs(chess.square_file(sq) - chess.square_file(king)) <= 1]
    center = [chess.square_name(sq) for sq in (chess.D4, chess.D5, chess.E4, chess.E5)
              if board.is_attacked_by(color, sq)]
    return {'king': chess.square_name(king), 'friendly_pawns_immediately_in_front_of_king': cover,
            'central_squares_attacked': center}


def reading_scene(handler, board, moves):
    if not isinstance(moves, list):
        raise ValueError('Provide the moves leading to this position.')
    before = last = None
    for uci in moves:
        if not isinstance(uci, str):
            raise ValueError('Invalid move in this position.')
        last = board.parse_uci(uci)
        if not last:
            raise ValueError('Null moves cannot be used in a position reading.')
        before = board.copy(stack=False)
        board.push(last)

    score, line = handler.assessment(board)
    outcome = board.outcome()
    facts = {
        'position': board.fen(), 'turn': 'White' if board.turn else 'Black',
        'white': visible_features(board, chess.WHITE), 'black': visible_features(board, chess.BLACK),
        'in_check': board.is_check(), 'engine_score_white_perspective': score,
        'outcome': outcome.result() + ' (' + outcome.termination.name + ')' if outcome else 'ongoing',
    }
    if last:
        facts['last_move'], facts['observed_change'] = narrate(before, last, board, line[0] if line else None)
    if line:
        move = line[0]
        reply = board.copy(stack=False)
        reply.push(move)
        facts['possible_next_move'], facts['effect_of_next_move'] = narrate(board, move, reply, None)
        facts['possible_line'] = board.variation_san(line)
        if reply.is_check():
            king = reply.king(reply.turn)
            for attacker in reply.checkers():
                between = list(chess.SquareSet(chess.between(attacker, king)))
                if between:
                    facts['open_checking_line_after_possible_move'] = {
                        'piece': chess.piece_name(reply.piece_type_at(attacker)),
                        'through': [chess.square_name(sq) for sq in between],
                        'toward_king': chess.square_name(king),
                    }
                    break
    svg = chess.svg.board(board, size=512, lastmove=last, check=board.king(board.turn) if board.is_check() else None)
    png = svg_to_bytes(svg_string=svg)
    return {'facts': facts, 'png': base64.b64encode(png).decode('ascii')}
