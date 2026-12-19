// Command schema derives the spec's field types from the effective bundle config.
// Unlike the input JSON schema, this includes read-only fields such as bundle.mode.
package main

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/databricks/cli/bundle/config"
	"github.com/databricks/cli/libs/structs/structaccess"
	"github.com/databricks/cli/libs/structs/structtag"
	"github.com/databricks/databricks-sdk-go/common/types/duration"
	"github.com/databricks/databricks-sdk-go/common/types/fieldmask"
	sdktime "github.com/databricks/databricks-sdk-go/common/types/time"
)

const header = `{-# LANGUAGE DataKinds, FlexibleInstances, FunctionalDependencies #-}
module Schema where

import GHC.TypeLits (Symbol)

data MapOf a
data ListOf a
data Opaque
class Has (s :: Symbol) r a | s r -> a
`

func main() {
	fmt.Print(schema(reflect.TypeFor[config.Root]()))
}

type graph struct {
	names map[reflect.Type]string
	queue []reflect.Type
}

func schema(root reflect.Type) string {
	g := graph{
		names: map[reflect.Type]string{root: "Config"},
		queue: []reflect.Type{root},
	}
	var out strings.Builder
	out.WriteString(header)
	for i := 0; i < len(g.queue); i++ {
		t := g.queue[i]
		fmt.Fprintf(&out, "\ndata %s -- %s\n", g.names[t], t)
		// Prefer a direct JSON field over a shadowed SDK field, as in libs/dyn/convert.
		seen := make(map[string]bool)
		embedded := []reflect.Type{t}
		for j := 0; j < len(embedded); j++ {
			for f := range embedded[j].Fields() {
				if !f.IsExported() || structtag.BundleTag(f.Tag.Get("bundle")).Internal() {
					continue
				}
				if structaccess.IsFlattenedEmbed(f) {
					elem := f.Type
					if elem.Kind() == reflect.Pointer {
						elem = elem.Elem()
					}
					embedded = append(embedded, elem)
					continue
				}
				name := structtag.JSONTag(f.Tag.Get("json")).Name()
				if name == "" || name == "-" || seen[name] {
					continue
				}
				seen[name] = true
				fmt.Fprintf(&out, "instance Has %q %s %s\n", name, g.names[t], g.typeName(f.Type))
			}
		}
	}
	return out.String()
}

func (g *graph) typeName(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// These SDK wrappers are strings in the resolved tree (see libs/dyn/convert).
	switch t {
	case reflect.TypeFor[duration.Duration](), reflect.TypeFor[sdktime.Time](), reflect.TypeFor[fieldmask.FieldMask]():
		return "String"
	}
	switch t.Kind() {
	case reflect.Struct:
		// Assign the name before descending. Job tasks can contain other tasks.
		if _, ok := g.names[t]; !ok {
			g.names[t] = fmt.Sprintf("T%d", len(g.names))
			g.queue = append(g.queue, t)
		}
		return g.names[t]
	case reflect.Slice:
		return "(ListOf " + g.typeName(t.Elem()) + ")"
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			panic("non-string config map key: " + t.String())
		}
		return "(MapOf " + g.typeName(t.Elem()) + ")"
	case reflect.String:
		return "String"
	case reflect.Bool:
		return "Bool"
	case reflect.Int, reflect.Int32, reflect.Int64:
		return "Int"
	case reflect.Float32, reflect.Float64:
		return "Double"
	case reflect.Interface:
		return "Opaque"
	default:
		panic("unsupported config type: " + t.String())
	}
}
