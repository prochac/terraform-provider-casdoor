// Copyright (c) HashiCorp, Inc.

package provider

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestMergeObjects_nestedLists(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ current, update, want string }{
		"known fields win, unknown ones are kept": {
			`{"signinMethods":[{"name":"a","rule":"x","skipMfa":true}]}`,
			`{"signinMethods":[{"name":"a","rule":""}]}`,
			`{"signinMethods":[{"name":"a","rule":"","skipMfa":true}]}`,
		},
		"reordered, added and removed": {
			`{"providers":[{"name":"a","new":1},{"name":"b","new":2},{"name":"c","new":3}]}`,
			`{"providers":[{"name":"c"},{"name":"d"},{"name":"a"}]}`,
			`{"providers":[{"name":"c","new":3},{"name":"d"},{"name":"a","new":1}]}`,
		},
		"same name, same fields": {
			`{"signinItems":[{"name":"a","new":1,"x":1},{"name":"a","new":1,"x":2}]}`,
			`{"signinItems":[{"name":"a"},{"name":"a"}]}`,
			`{"signinItems":[{"name":"a","new":1},{"name":"a","new":1}]}`,
		},
		"same name inserted": {
			`{"signinItems":[{"name":"a","new":1}]}`,
			`{"signinItems":[{"name":"a"},{"name":"a"}]}`,
			`{"signinItems":[{"name":"a"},{"name":"a"}]}`,
		},
		"same provider inserted": {
			`{"providers":[{"name":"a","new":1}]}`,
			`{"providers":[{"name":"a"},{"name":"a"}]}`,
			`{"providers":[{"name":"a","new":1},{"name":"a","new":1}]}`,
		},
		"key of two fields": {
			`{"managedAccounts":[{"application":"x","username":"a","new":1}]}`,
			`{"managedAccounts":[{"application":"x","username":"b"}]}`,
			`{"managedAccounts":[{"application":"x","username":"b"}]}`,
		},
		"cleared":             {`{"providers":[{"name":"a","new":1}]}`, `{"providers":[]}`, `{"providers":[]}`},
		"cleared with null":   {`{"providers":[{"name":"a","new":1}]}`, `{"providers":null}`, `{"providers":null}`},
		"was null":            {`{"providers":null}`, `{"providers":[{"name":"a"}]}`, `{"providers":[{"name":"a"}]}`},
		"list of names":       {`{"providers":["a","b"]}`, `{"providers":["b"]}`, `{"providers":["b"]}`},
		"maps are not merged": {`{"properties":{"a":"1"}}`, `{"properties":{"b":"2"}}`, `{"properties":{"b":"2"}}`},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			merged, err := mergeObjects([]byte(test.current), []byte(test.update))
			if err != nil {
				t.Fatal(err)
			}
			var got, want any
			if err := json.Unmarshal(merged, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(test.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %s, want %s", merged, test.want)
			}
		})
	}
}

func TestSecretToSDK(t *testing.T) {
	t.Parallel()

	null, empty, value := types.StringNull(), types.StringValue(""), types.StringValue("x")
	tests := map[string]struct {
		server      string
		plan, state types.String
		want        string
	}{
		"created without":                          {"", empty, null, ""},
		"set outside Terraform":                    {"***", null, null, "***"},
		"set outside Terraform, state not updated": {"***", empty, empty, "***"},
		"explicitly empty":                         {"***", empty, null, ""},
		"removed from the configuration":           {"***", empty, value, ""},
		"unchanged":                                {"***", value, value, "x"},
		"not masked":                               {"y", empty, empty, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := secretToSDK(test.server, test.plan, test.state); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}
