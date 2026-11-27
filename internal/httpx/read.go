package httpx

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
)

func ReadCapped(r io.Reader, max int64) ([]byte, error) {
	if max < 0 {
		max = 0
	}
	body, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > max {
		return nil, fmt.Errorf("httpx: response exceeds %d bytes", max)
	}
	return body, nil
}

func DecodeCapped(r io.Reader, max int64, v any) error {
	body, err := ReadCapped(r, max)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

type StatusError struct {
	Status  int
	Snippet string
}

func (e *StatusError) Error() string {
	if e.Snippet == "" {
		return "http " + strconv.Itoa(e.Status)
	}
	return "http " + strconv.Itoa(e.Status) + ": " + e.Snippet
}
