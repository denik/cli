package main

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSchema(t *testing.T) {
	type Embedded struct {
		Shadowed string `json:"count"`
		Flag     *bool  `json:"flag,omitempty"`
	}
	type Item struct {
		*Embedded
		Count    int64   `json:"count"`
		Children []*Item `json:"children,omitempty"`
	}
	type Root struct {
		Items    map[string]*Item `json:"items"`
		Mode     string           `json:"mode" bundle:"readonly"`
		Internal string           `json:"secret" bundle:"internal"`
		Ignored  []string         `json:"-"`
	}

	got := schema(reflect.TypeFor[Root]())
	assert.Equal(t, header+`
data Config -- main.Root
instance Has "items" Config (MapOf T1)
instance Has "mode" Config String

data T1 -- main.Item
instance Has "count" T1 Int
instance Has "children" T1 (ListOf T1)
instance Has "flag" T1 Bool
`, got)
}
