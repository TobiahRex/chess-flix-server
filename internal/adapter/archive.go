package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type Archive struct{ Client *http.Client }

func (a Archive) Read(ctx context.Context, path string) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.chess.com/pub/player/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ChessFlix/1.0 (https://github.com/TobiahRex/chess-flix)")
	res, err := a.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("chess.com: %s", res.Status)
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid archive response")
	}
	return data, nil
}
