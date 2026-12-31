package generators

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"relay/core/types"
)

const selfEvident = "-"

var rawJSON = reflect.TypeOf(json.RawMessage(nil))

func SortedEvents(wire types.Wire) []types.WireMessage {
	return slices.SortedStableFunc(slices.Values(wire.Events), func(a, b types.WireMessage) int {
		return strings.Compare(a.Type, b.Type)
	})
}

func jsonName(f reflect.StructField) (string, bool) {
	name := strings.Split(f.Tag.Get("json"), ",")[0]
	return name, name != "" && name != "-"
}

func reflectFields(v any) []types.StructField {
	t := reflect.TypeOf(v)
	out := make([]types.StructField, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, ok := jsonName(f)
		if !ok {
			continue
		}
		out = append(out, types.StructField{Name: f.Name, JSON: tag, Type: wireType(f.Type)})
	}
	return out
}

func wireType(t reflect.Type) string {
	if t == rawJSON {
		return "json.RawMessage"
	}
	if t.Kind() == reflect.Pointer {
		return wireType(t.Elem()) + " or null"
	}
	return t.String()
}

func meaning(f reflect.StructField) string {
	if told := f.Tag.Get("desc"); told != selfEvident {
		return told
	}
	return ""
}

func StatsFields(t reflect.Type, prefix string) []types.StatsField {
	out := make([]types.StatsField, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, ok := jsonName(f)
		if !ok {
			continue
		}
		path := prefix + name
		if f.Type.Kind() == reflect.Struct {
			out = append(out, types.StatsField{JSON: path, Type: "object", Note: meaning(f)})
			out = append(out, StatsFields(f.Type, path+".")...)
			continue
		}
		out = append(out, types.StatsField{JSON: path, Type: wireType(f.Type), Note: meaning(f)})
	}
	return out
}
