"""Offline tools for calibrating and plotting the position features."""
import argparse
from collections import defaultdict
from datetime import date
import io
import json
from pathlib import Path
import statistics

import chess.pgn

from services.chess_dot_com_service import ChessDotComService
from services.radar_service import RadarService


def train_stats_by_username(username, limit=1000):
    samples = defaultdict(list)
    radar = RadarService()
    games = ChessDotComService().get_games_by_username(username, get_pgns=True, limit=limit)
    count = 0
    for pgn in games:
        game = chess.pgn.read_game(io.StringIO(pgn))
        if not game or game.headers.get('Variant', 'Standard') not in ('Standard', 'Chess'):
            continue
        board = game.board()
        count += 1
        for move in game.mainline_moves():
            board.push(move)
            for name, feature in radar.features(board).items():
                samples[name].extend([feature['white_score'], feature['black_score']])
    if not samples:
        raise ValueError('No positions were available for training.')
    stats = {
        name: {'std_dev': statistics.stdev(values), 'mean': statistics.mean(values),
               'mode': statistics.mode(values), 'max': max(values), 'min': min(values)}
        for name, values in samples.items()
    }
    return {'username': username, 'game_count': count, 'trained_stats': stats}


def plot_radar(attributes):
    import math
    import matplotlib.pyplot as plt

    angles = [math.tau * index / len(attributes) for index in range(len(attributes))]
    _, axis = plt.subplots(subplot_kw={'polar': True})
    for label in ('White', 'Black'):
        values = [attr[f'{label.lower()}_score'] for attr in attributes.values()]
        axis.plot(angles + angles[:1], values + values[:1], label=label)
    axis.set_xticks(angles, labels=list(attributes))
    axis.set_ylim(0, 10)
    axis.legend()
    plt.show()


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('username')
    parser.add_argument('--limit', type=int, default=1000)
    args = parser.parse_args()
    result = train_stats_by_username(args.username, args.limit)
    filename = Path(f'trained_stats_{args.username}_{args.limit}_{date.today()}.json')
    filename.write_text(json.dumps(result, indent=4))
