package fakesys

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// (taken over from lite-addon-devices' internal/fakesys/convert.go)

// decodeRequest reads a JSON-RPC request: its method, its id and its parameters in the types the
// XML-RPC encoder takes, as lite-rpc turns them - a whole number is an i4, a number with a
// fraction or an exponent a double, {"double": n} a double whatever n looks like, an object a
// struct, an array an array.
func decodeRequest(body []byte) (method string, id any, params []any, err error) {
	var req struct {
		Method string `json:"method"`
		Params any    `json:"params"`
		ID     any    `json:"id"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		return "", nil, nil, err
	}
	switch p := req.Params.(type) {
	case nil:
		return req.Method, req.ID, nil, nil
	case []any:
		out := make([]any, len(p))
		for i, v := range p {
			c, err := xmlValue(v)
			if err != nil {
				return "", req.ID, nil, err
			}
			out[i] = c
		}
		return req.Method, req.ID, out, nil
	}
	return "", req.ID, nil, errors.New("params must be an array")
}

func xmlValue(v any) (any, error) {
	switch x := v.(type) {
	case json.Number:
		if !strings.ContainsAny(x.String(), ".eE") {
			n, err := x.Int64()
			if err != nil || n > 1<<31-1 || n < -(1<<31) {
				return nil, fmt.Errorf("the number %s is outside an i4", x)
			}
			return int(n), nil
		}
		return x.Float64()
	case map[string]any:
		if d, ok := x["double"]; ok && len(x) == 1 {
			if n, ok := d.(json.Number); ok {
				return n.Float64()
			}
			return nil, errors.New(`{"double"} needs a number`)
		}
		out := make(map[string]any, len(x))
		for k, e := range x {
			c, err := xmlValue(e)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			c, err := xmlValue(e)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	}
	// string, bool, nil
	return v, nil
}
