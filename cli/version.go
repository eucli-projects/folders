package release

import (
	_ "embed"
	"encoding/json"
	"errors"
)

//go:embed release.json
var metadata []byte

func Version() (string, error) {
	var info struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(metadata, &info); err != nil {
		return "", err
	}
	if info.Version == "" {
		return "", errors.New("missing folders-cli version")
	}
	return info.Version, nil
}
