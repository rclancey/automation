package automation

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"
)

func asString(val any) string {
	s, _ := asStringOrError(val)
	return s
}

func asStringOrError(val any) (string, error) {
	switch tval := val.(type) {
	case string:
		return tval, nil
	case []byte:
		return string(tval), nil
	case bool:
		if tval {
			return "true", nil
		}
		return "false", nil
	case float64:
		return strconv.FormatFloat(tval, 'f', -1, 64), nil
	case float32:
		return strconv.FormatFloat(float64(tval), 'f', -1, 32), nil
	case int:
		return strconv.FormatInt(int64(tval), 10), nil
	case int64:
		return strconv.FormatInt(int64(tval), 10), nil
	case int32:
		return strconv.FormatInt(int64(tval), 10), nil
	case int16:
		return strconv.FormatInt(int64(tval), 10), nil
	case int8:
		return strconv.FormatInt(int64(tval), 10), nil
	case uint:
		return strconv.FormatUint(uint64(tval), 10), nil
	case uint64:
		return strconv.FormatUint(uint64(tval), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(tval), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(tval), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(tval), 10), nil
	case fmt.Stringer:
		return tval.String(), nil
	}
	return "", fmt.Errorf("can't convert %T to string", val)
}

func asInteger(val any) int64 {
	i, _ := asIntegerOrError(val)
	return i
}

func asIntegerOrError(val any) (int64, error) {
	switch tval := val.(type) {
	case string:
		f, err := strconv.ParseInt(tval, 10, 64)
		if err != nil {
			return 0, err
		}
		return f, nil
	case []byte:
		f, err := strconv.ParseInt(string(tval), 10, 64)
		if err != nil {
			return 0, err
		}
		return f, nil
	case bool:
		if tval {
			return 1, nil
		}
		return 0, nil
	case float64:
		return int64(math.Round(tval)), nil
	case float32:
		return int64(math.Round(float64(tval))), nil
	case int:
		return int64(tval), nil
	case int64:
		return tval, nil
	case int32:
		return int64(tval), nil
	case int16:
		return int64(tval), nil
	case int8:
		return int64(tval), nil
	case uint:
		return int64(tval), nil
	case uint64:
		return int64(tval), nil
	case uint32:
		return int64(tval), nil
	case uint16:
		return int64(tval), nil
	case uint8:
		return int64(tval), nil
	}
	return 0, fmt.Errorf("can't convert %T to integer", val)
}

func asNumber(val any) float64 {
	f, _ := asNumberOrError(val)
	return f
}

func asNumberOrError(val any) (float64, error) {
	switch tval := val.(type) {
	case string:
		f, err := strconv.ParseFloat(tval, 64)
		if err != nil {
			return math.NaN(), err
		}
		return f, nil
	case []byte:
		f, err := strconv.ParseFloat(string(tval), 64)
		if err != nil {
			return math.NaN(), err
		}
		return f, nil
	case bool:
		if tval {
			return 1, nil
		}
		return 0, nil
	case float64:
		return tval, nil
	case float32:
		return float64(tval), nil
	case int:
		return float64(tval), nil
	case int64:
		return float64(tval), nil
	case int32:
		return float64(tval), nil
	case int16:
		return float64(tval), nil
	case int8:
		return float64(tval), nil
	case uint:
		return float64(tval), nil
	case uint64:
		return float64(tval), nil
	case uint32:
		return float64(tval), nil
	case uint16:
		return float64(tval), nil
	case uint8:
		return float64(tval), nil
	}
	return math.NaN(), fmt.Errorf("can't convert %T to number", val)
}

func asBool(val any) bool {
	b, _ := asBoolOrError(val)
	return b
}

func asBoolOrError(val any) (bool, error) {
	switch tval := val.(type) {
	case string:
		switch strings.ToLower(tval) {
		case "", "false", "f", "no", "n":
			return false, nil
		default:
			return true, nil
		}
	case []byte:
		switch strings.ToLower(string(tval)) {
		case "", "false", "f", "no", "n":
			return false, nil
		default:
			return true, nil
		}
	case bool:
		return tval, nil
	case float64:
		return tval > 0, nil
	case float32:
		return tval > 0, nil
	case int:
		return tval > 0, nil
	case int64:
		return tval > 0, nil
	case int32:
		return tval > 0, nil
	case int16:
		return tval > 0, nil
	case int8:
		return tval > 0, nil
	case uint:
		return tval > 0, nil
	case uint64:
		return tval > 0, nil
	case uint32:
		return tval > 0, nil
	case uint16:
		return tval > 0, nil
	case uint8:
		return tval > 0, nil
	}
	return false, fmt.Errorf("can't convert %T to boolean", val)
}

func asTime(val any) time.Time {
	t, _ := asTimeOrError(val)
	return t
}

func asTimeOrError(val any) (time.Time, error) {
	switch xval := val.(type) {
	case time.Time:
		return xval, nil
	case Time:
		return time.Unix(xval.Ns/1e9, xval.Ns%1e9), nil
	case string:
		layouts := []string{
			time.RFC3339Nano,
			time.RFC3339,
			time.RFC822Z,
			time.RFC822,
			time.RFC850,
			time.RFC1123Z,
			time.RFC1123,
			time.ANSIC,
			time.UnixDate,
			time.RubyDate,
			http.TimeFormat,
			time.DateTime,
			time.StampNano,
			time.StampMicro,
			time.StampMilli,
			time.Stamp,
		}
		for _, layout := range layouts {
			t, err := time.ParseInLocation(layout, xval, time.Local)
			if err == nil {
				return t, nil
			}
		}
		return time.Time{}, fmt.Errorf("can't parse '%s' as time", xval)
	case int, int64, int32, int16, int8, uint, uint64, uint32, uint16, uint8:
		// assumes time values are later than 2001-09-09T01:46:40Z (epoch + 1e9 seconds)
		// and earlier than 9999-12-31T12:59:59Z
		n := asInteger(xval)
		if n > 1e18 {
			return time.Unix(n/1e9, n%1e9), nil
		}
		if n > 1e15 {
			return time.UnixMicro(n), nil
		}
		if n > 1e12 {
			return time.UnixMilli(n), nil
		}
		return time.Unix(n, 0), nil
	case float64, float32:
		// assumes time values are later than 2001-09-09T01:46:40Z (epoch + 1e9 seconds)
		// and earlier than 9999-12-31T12:59:59Z
		n := asNumber(xval)
		var ns int64
		if n > 1e18 {
			ns = int64(n)
		} else if n > 1e15 {
			ns = int64(n * 1e3)
		} else if n > 1e12 {
			ns = int64(n * 1e6)
		} else {
			ns = int64(n * 1e9)
		}
		return time.Unix(ns/1e9, ns%1e9).Local(), nil
	}
	return time.Time{}, fmt.Errorf("can't convert %T to time", val)
}

func asArray(val any) []any {
	a, _ := asArrayOrError(val)
	return a
}

func asArrayOrError(val any) ([]any, error) {
	switch tval := val.(type) {
	case []any:
		return tval, nil
	case string:
		obj := []any{}
		err := json.Unmarshal([]byte(tval), &obj)
		if err == nil {
			return obj, nil
		}
	case []byte:
		obj := []any{}
		err := json.Unmarshal(tval, &obj)
		if err == nil {
			return obj, nil
		}
	}
	data, err := json.Marshal(val)
	if err == nil {
		a := []any{}
		err = json.Unmarshal(data, &a)
		if err == nil {
			return a, nil
		}
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		a := make([]any, rv.Len())
		for i := range rv.Len() {
			a[i] = rv.Index(i).Interface()
		}
		return a, nil
	}
	return []any{val}, nil
}

func asObject(val any) map[string]any {
	o, _ := asObjectOrError(val)
	return o
}

func asObjectOrError(val any) (map[string]any, error) {
	switch tval := val.(type) {
	case map[string]any:
		return tval, nil
	case string:
		obj := map[string]any{}
		err := json.Unmarshal([]byte(tval), &obj)
		if err == nil {
			return obj, nil
		}
	case []byte:
		obj := map[string]any{}
		err := json.Unmarshal(tval, &obj)
		if err == nil {
			return obj, nil
		}
	}
	data, err := json.Marshal(val)
	if err == nil {
		m := map[string]any{}
		err = json.Unmarshal(data, &m)
		if err == nil {
			return m, nil
		}
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return nil, nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.Map {
		m := map[string]any{}
		iter := rv.MapRange()
		for iter.Next() {
			m[asString(iter.Key().Interface())] = iter.Value().Interface()
		}
		return m, nil
	}
	if rv.Kind() == reflect.Struct {
		m := map[string]any{}
		rt := rv.Type()
		for i := range rt.NumField() {
			field := rt.Field(i)
			if field.PkgPath != "" {
				continue
			}
			m[field.Name] = rv.Field(i).Interface()
		}
		return m, nil
	}
	return nil, fmt.Errorf("can't convert %T to object", val)
}
