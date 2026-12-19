package automation

import (
	"encoding/json"
	//"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/ext"
	//"github.com/eclipse/paho.mqtt.golang"
	"github.com/theory/jsonpath"
)

var jsonpathDoubleFunction = cel.Function(
	"jsonDouble",
	cel.Overload(
		"jsonDouble_string_string",
		[]*cel.Type{cel.StringType, cel.StringType},
		cel.DoubleType,
		cel.FunctionBinding(func(args ...ref.Val) ref.Val {
			if len(args) != 2 {
				slog.Error("invalid args", "expected", 2, "got", len(args))
			}
			data := args[0].(types.String)
			query := args[1].(types.String)
			var obj any
			err := json.Unmarshal([]byte(data), &obj)
			if err != nil {
				slog.Error("error unmarshaling json", "err", err, "data", string(data))
				return nil
			}
			jp, err := jsonpath.Parse(string(query))
			if err != nil {
				slog.Error("error parsing jsonpath query", "err", err, "query", string(query))
				return nil
			}
			result := jp.Select(obj)
			if len(result) != 1 {
				return types.Double(math.NaN())
			}
			switch val := result[0].(type) {
			case float64:
				return types.Double(val)
			case int:
				return types.Double(float64(val))
			case string:
				f, err := strconv.ParseFloat(val, 64)
				if err != nil {
					return types.Double(math.NaN())
				}
				return types.Double(f)
			case bool:
				if val {
					return types.Double(1.0)
				}
				return types.Double(0.0)
			default:
				return types.Double(math.NaN())
			}
		}),
	),
)

var jsonpathStringFunction = cel.Function(
	"jsonString",
	cel.Overload(
		"jsonString_string_string",
		[]*cel.Type{cel.StringType, cel.StringType},
		cel.StringType,
		cel.FunctionBinding(func(args ...ref.Val) ref.Val {
			data := args[0].(types.String)
			query := args[1].(types.String)
			var obj any
			err := json.Unmarshal([]byte(data), &obj)
			if err != nil {
				return nil
			}
			jp, err := jsonpath.Parse(string(query))
			if err != nil {
				return nil
			}
			result := jp.Select(obj)
			if len(result) != 1 {
				return types.String("")
			}
			switch val := result[0].(type) {
			case string:
				return types.String(val)
			case float64:
				return types.String(strconv.FormatFloat(val, 'f', -1, 64))
			case int:
				return types.String(strconv.Itoa(val))
			case bool:
				if val {
					return types.String("true")
				}
				return types.String("false")
			default:
				return types.String("")
			}
		}),
	),
)

var jsonpathBoolFunction = cel.Function(
	"jsonBool",
	cel.Overload(
		"jsonBool_string_string",
		[]*cel.Type{cel.StringType, cel.StringType},
		cel.StringType,
		cel.FunctionBinding(func(args ...ref.Val) ref.Val {
			data := args[0].(types.String)
			query := args[1].(types.String)
			var obj any
			err := json.Unmarshal([]byte(data), &obj)
			if err != nil {
				return nil
			}
			jp, err := jsonpath.Parse(string(query))
			if err != nil {
				return nil
			}
			result := jp.Select(obj)
			if len(result) != 1 {
				return types.Bool(false)
			}
			switch val := result[0].(type) {
			case bool:
				return types.Bool(val)
			case float64:
				return types.Bool(val > 0)
			case int:
				return types.Bool(val > 0)
			case string:
				switch strings.ToLower(val) {
				case "false", "f", "no", "n", "":
					return types.Bool(false)
				default:
					return types.Bool(true)
				}
			default:
				return types.Bool(false)
			}
		}),
	),
)

var sonyRemoteCodeFunction = cel.Function(
	"sonyRemote",
	cel.Overload(
		"sonyRemote_string",
		[]*cel.Type{cel.StringType},
		types.NewListType(types.IntType),
		cel.FunctionBinding(func(args ...ref.Val) ref.Val {
			if len(args) != 1 {
				slog.Error("invalid args", "expected", 1, "got", len(args))
			}
			nameString := string(args[0].(types.String))
			names := strings.Split(nameString, " ")
			codes := make(SonyRemoteKeySequence, 0, len(names))
			for _, name := range names {
				code, ok := SonyCodes[name]
				if ok {
					codes = append(codes, code)
				}
			}
			return types.DefaultTypeAdapter.NativeToValue(codes.IRTimings())
		}),
	),
)

var customTypes = []cel.EnvOption{}

func RegisterCustomType[T any](name string) {
	customTypes = append(customTypes, cel.Types(types.NativeTypeFor[T](
		types.NativeTypeAlias(name),
		types.ParseStructTags(true),
	)))
}

var customFuncs = []cel.EnvOption{
	jsonpathDoubleFunction,
	jsonpathStringFunction,
	jsonpathBoolFunction,
	sonyRemoteCodeFunction,
}

var extOpts = []cel.EnvOption{
	cel.OptionalTypes(),
	ext.Encoders(),
	ext.Lists(),
	ext.Math(),
	ext.Regex(),
	ext.Sets(),
	ext.Strings(),
}
