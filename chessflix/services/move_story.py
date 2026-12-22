"""Observable move consequences for the game review, derived from legal positions."""
import chess

CENTER = {chess.D4, chess.E4, chess.D5, chess.E5}
VALUE = {chess.PAWN: 1, chess.KNIGHT: 3, chess.BISHOP: 3, chess.ROOK: 5, chess.QUEEN: 9, chess.KING: 0}


def captured(board, move):
    return chess.PAWN if board.is_en_passant(move) else board.piece_type_at(move.to_square)


def narrate(before, move, after, reply):
    side = 'White' if before.turn else 'Black'
    opponent = 'Black' if before.turn else 'White'
    piece = before.piece_type_at(move.from_square)
    name = chess.piece_name(piece)
    taken = captured(before, move)
    if before.is_castling(move):
        flank = 'kingside' if before.is_kingside_castling(move) else 'queenside'
        title = f'{side} castles {flank}.'
    elif move.promotion:
        title = f'{side} promotes a pawn to a {chess.piece_name(move.promotion)}.'
    elif before.is_en_passant(move):
        title = f'{side} captures a pawn en passant.'
    elif taken:
        title = f'{side} captures a {chess.piece_name(taken)} with the {name}.'
    elif piece == chess.PAWN:
        title = f'{side} advances a pawn' + (' into the center.' if move.to_square in CENTER else '.')
    elif piece in (chess.KNIGHT, chess.BISHOP) and chess.square_rank(move.from_square) == (0 if before.turn else 7) and chess.square_rank(move.to_square) != chess.square_rank(move.from_square):
        title = f'{side} brings a {name} off the back rank.'
    else:
        title = f'{side} moves the {name}.'

    if after.is_checkmate():
        return title, f'The {opponent.lower()} king is in check and has no legal escape. {side} wins.'
    if after.is_stalemate():
        return title, f'{opponent} has no legal move and the king is safe. The game is drawn by stalemate.'
    if after.is_insufficient_material():
        return title, 'The remaining material is insufficient for either side to give checkmate.'
    if after.is_check():
        replies = after.legal_moves.count()
        detail = f'{opponent} has only one legal reply.' if replies == 1 else f'{opponent} has {replies} legal ways to answer.'
        return title, f'The move gives check. {detail}'
    if reply:
        answer = after.copy(stack=False)
        answer.push(reply)
        attacker = chess.piece_name(after.piece_type_at(reply.from_square))
        if answer.is_checkmate():
            return title, f'{opponent} can now give checkmate in one move with the {attacker}.'
        victim = captured(after, reply)
        if victim and not after.is_en_passant(reply) and not after.is_attacked_by(before.turn, reply.to_square):
            target = chess.piece_name(victim)
            if before.piece_at(reply.to_square) == after.piece_at(reply.to_square) and before.is_attacked_by(before.turn, reply.to_square):
                return title, f'The move leaves the {target} without a defender. {opponent} can take it with the {attacker}.'
            return title, f'{opponent} can take the undefended {target} with the {attacker}.'
    if before.is_castling(move):
        return title, 'The king moves toward the corner and the rook comes inside it in the same move.'
    own = before.turn
    old_attacks = before.attacks(move.from_square)
    attacks = after.attacks(move.to_square) & after.pin(own, move.to_square)
    new_targets = [s for s in (attacks - old_attacks) if after.color_at(s) == (not own)]
    if new_targets:
        target = max(new_targets, key=lambda s: VALUE[after.piece_type_at(s)])
        return title, f'The {chess.piece_name(after.piece_type_at(move.to_square))} now attacks a {opponent.lower()} {chess.piece_name(after.piece_type_at(target))}.'
    if before.is_check():
        return title, f'The {side.lower()} king is out of check.'
    for slider in (chess.BISHOP, chess.ROOK, chess.QUEEN):
        for sq in before.pieces(slider, own) & after.pieces(slider, own):
            opened = (after.attacks(sq) - before.attacks(sq)) - chess.SquareSet(after.occupied_co[own])
            if opened and move.from_square in before.attacks(sq):
                return title, f'Vacating that square opens a line for the {chess.piece_name(slider)}.'
    center = len(set(attacks) & CENTER)
    if center:
        noun = 'square' if center == 1 else 'squares'
        return title, f'From here the {chess.piece_name(after.piece_type_at(move.to_square))} covers {center} central {noun}.'
    if taken:
        return title, f'The {side.lower()} {chess.piece_name(after.piece_type_at(move.to_square))} occupies the capture square.'
    if after.is_attacked_by(own, move.to_square):
        return title, f'Another {side.lower()} piece guards its new square.'
    return title, f'No other {side.lower()} piece guards its new square.'
