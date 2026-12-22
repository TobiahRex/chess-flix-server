import os
import re
from functools import lru_cache
from pathlib import Path

import chess
import requests
from flask import Flask, abort, jsonify, request
from flask_cors import CORS
from werkzeug.exceptions import HTTPException

from handlers.evaluation_handler import EvaluationHandler
from services.chess_dot_com_service import fetch_public_data
from services.radar_service import RadarService
from services.stockfish_service import StockfishService

app = Flask(__name__)
local_origins = 'http://localhost:3000,http://127.0.0.1:3000'
origins = os.environ.get('CHESS_FLIX_ORIGINS', local_origins)
CORS(app, origins=[origin.strip() for origin in origins.split(',')], allow_headers='Content-Type')

stats_file = Path(__file__).parent / 'services' / 'radar_reference.json'
engine = StockfishService()
evaluation = EvaluationHandler(engine, RadarService.from_file(stats_file))


@app.errorhandler(HTTPException)
def http_error(error):
    return jsonify(error=error.description), error.code


@app.errorhandler(Exception)
def service_error(error):
    app.logger.exception('Chess study request failed')
    return jsonify(error='The analysis service is unavailable. Please try again.'), 503


def analysis_request():
    data = request.get_json()
    if not isinstance(data, dict) or not isinstance(data.get('fen'), str):
        abort(400, 'Provide a chess position in FEN format.')
    try:
        board = chess.Board(data['fen'])
    except ValueError:
        abort(400, 'Invalid FEN.')
    if not board.is_valid():
        abort(400, 'The FEN describes an invalid chess position.')
    return data, board


def integer_option(data, key, maximum):
    value = data.get(key)
    if isinstance(value, str) and value.isascii() and value.isdecimal():
        value = int(value)
    if type(value) is not int or not 1 <= value <= maximum:
        abort(400, f'{key} must be a whole number from 1 to {maximum}.')
    return value


@app.get('/')
def health():
    return 'Server is running'


@app.post('/reset')
def reset():
    engine.reset()
    return jsonify(message='Stockfish reset')


@app.post('/eval/game')
def game():
    data, board = analysis_request()
    moves = data.get('moves')
    if not isinstance(moves, list) or not all(isinstance(move, str) for move in moves):
        abort(400, 'Provide a list of UCI moves.')
    try:
        return jsonify(evaluation.game(board, moves))
    except chess.InvalidMoveError as error:
        abort(400, str(error))


@app.post('/eval/position')
def position():
    _, board = analysis_request()
    return jsonify(evaluation.position(board))


@app.post('/eval/previews')
def previews():
    data, board = analysis_request()
    return jsonify(evaluation.previews(board, integer_option(data, 'previewCount', 6), integer_option(data, 'depth', 40)))


def archive_data(suffix):
    try:
        return jsonify(fetch_public_data(f'tobiahsrex/games/{suffix}'))
    except requests.RequestException:
        abort(502, 'Chess.com could not be reached. Please try again.')


@app.get('/archive')
def archives():
    return archive_data('archives')


@app.get('/archive/<int:year>/<month>')
def archive_month(year, month):
    if len(month) != 2 or not month.isascii() or not month.isdigit() or not 1 <= int(month) <= 12:
        abort(400, 'Invalid archive month.')
    return archive_data(f'{year}/{month}')


@lru_cache(maxsize=256)
def player_avatar(username):
    return fetch_public_data(username).get('avatar')


@app.get('/archive/players/<username>')
def archive_player(username):
    if not re.fullmatch(r'[a-zA-Z0-9_-]{1,50}', username):
        abort(400, 'Invalid player name.')
    try:
        return jsonify(avatar=player_avatar(username.lower()))
    except requests.RequestException:
        abort(502, 'Chess.com could not load this player.')


if __name__ == '__main__':
    app.run(host='0.0.0.0', port=int(os.environ.get('PORT', '5000')))
