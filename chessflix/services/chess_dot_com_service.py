from datetime import datetime, timezone

import requests


def fetch_public_data(path):
    response = requests.get(
        f'https://api.chess.com/pub/player/{path}',
        headers={'User-Agent': 'ChessFlix/1.0 (https://github.com/TobiahRex/chess-flix)'},
        timeout=15,
    )
    response.raise_for_status()
    return response.json()


class ChessDotComService:
    def get_games_by_username(self, username, get_pgns=False, limit=1000):
        games = []
        archives = fetch_public_data(f'{username}/games/archives')['archives']
        for archive in reversed(archives):
            month = archive.rsplit('/games/', 1)[1]
            for game in fetch_public_data(f'{username}/games/{month}')['games']:
                if len(games) >= limit:
                    return games
                games.append(game['pgn'] if get_pgns else self.game_summary(game, username))
        return games

    @staticmethod
    def game_summary(game, username):
        color = 'white' if game['white']['username'].lower() == username.lower() else 'black'
        result = game[color]['result']
        opponent = game['black' if color == 'white' else 'white']
        summary = dict(game, my_color=color, my_rating=game[color]['rating'], link=game['url'])
        summary['result'] = 'win' if result == 'win' else 'loss' if opponent['result'] == 'win' else 'draw'
        for key in ('start_time', 'end_time'):
            if key in game:
                summary[key] = datetime.fromtimestamp(game[key], timezone.utc).isoformat()
        return summary
