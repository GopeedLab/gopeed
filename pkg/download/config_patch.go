package download

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/GopeedLab/gopeed/pkg/base"
)

// PatchConfig merges only supplied fields into the latest committed config.
// Required sections cannot be removed. Nested null deletes a member, so
// typed fields fall back to their zero value or protocol default.
func (d *Downloader) PatchConfig(body []byte) error {
	var patch map[string]any
	if !json.Valid(body) {
		return errors.New("invalid config patch")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&patch); err != nil || patch == nil {
		return errors.New("config patch must be an object")
	}
	for key, value := range patch {
		if value == nil {
			return fmt.Errorf("cannot remove config field %q", key)
		}
	}
	if protocols, ok := patch["protocolConfig"].(map[string]any); ok {
		for name, value := range protocols {
			if _, ok := value.(map[string]any); !ok {
				return fmt.Errorf("protocol %q must be an object", name)
			}
		}
	}
	return d.updateConfig(func(current *base.DownloaderStoreConfig) (*base.DownloaderStoreConfig, error) {
		raw, err := json.Marshal(current)
		if err != nil {
			return nil, err
		}
		var merged map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&merged); err != nil {
			return nil, err
		}
		mergeConfigObject(merged, patch)
		raw, err = json.Marshal(merged)
		if err != nil {
			return nil, err
		}
		var next base.DownloaderStoreConfig
		dec = json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&next); err != nil {
			return nil, err
		}
		return &next, nil
	})
}

func mergeConfigObject(dst, patch map[string]any) {
	for key, value := range patch {
		switch value := value.(type) {
		case nil:
			delete(dst, key)
		case map[string]any:
			child, _ := dst[key].(map[string]any)
			if child == nil {
				child = make(map[string]any)
			}
			mergeConfigObject(child, value)
			dst[key] = child
		default:
			dst[key] = value
		}
	}
}
