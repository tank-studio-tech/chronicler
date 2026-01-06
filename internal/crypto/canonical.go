package crypto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

func CanonicalJSON(value any) ([]byte, error) {
	var buf bytes.Buffer
	if err := encodeCanonical(&buf, value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeCanonical(w io.Writer, value any) error {
	switch v := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if _, err := w.Write([]byte("{")); err != nil {
			return err
		}
		for i, key := range keys {
			if i > 0 {
				if _, err := w.Write([]byte(",")); err != nil {
					return err
				}
			}
			encodedKey, err := json.Marshal(key)
			if err != nil {
				return err
			}
			if _, err := w.Write(encodedKey); err != nil {
				return err
			}
			if _, err := w.Write([]byte(":")); err != nil {
				return err
			}
			if err := encodeCanonical(w, v[key]); err != nil {
				return err
			}
		}
		_, err := w.Write([]byte("}"))
		return err
	case []any:
		if _, err := w.Write([]byte("[")); err != nil {
			return err
		}
		for i, item := range v {
			if i > 0 {
				if _, err := w.Write([]byte(",")); err != nil {
					return err
				}
			}
			if err := encodeCanonical(w, item); err != nil {
				return err
			}
		}
		_, err := w.Write([]byte("]"))
		return err
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("encode json: %w", err)
		}
		_, err = w.Write(encoded)
		return err
	}
}
