// Copyright (c) HashiCorp, Inc.

package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
)

func init() {
	casdoorsdk.SetHttpClient(unknownFieldKeeper{next: &http.Client{}})
}

// unknownFieldKeeper adds the fields the SDK does not know to its update
// requests. Casdoor overwrites every column on update, and its releases add
// fields faster than the SDK follows, so a request with only the SDK's fields
// resets the others, such as an application's disableSelfSignup. The same holds
// for the entries of nested lists.
type unknownFieldKeeper struct {
	next casdoorsdk.HttpClient
}

func (c unknownFieldKeeper) Do(req *http.Request) (*http.Response, error) {
	prefix, kind, ok := strings.Cut(req.URL.Path, "/api/update-")
	if !ok || req.Method != http.MethodPost || req.Body == nil {
		return c.next.Do(req)
	}

	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	_ = req.Body.Close()

	current, err := c.get(req, prefix+"/api/get-"+kind)
	if err != nil {
		return nil, fmt.Errorf("reading the %s before its update: %w", kind, err)
	}

	merged, err := mergeObjects(current, body)
	if err != nil {
		return nil, fmt.Errorf("merging the %s with its update: %w", kind, err)
	}

	req = req.Clone(req.Context())
	req.Body = io.NopCloser(bytes.NewReader(merged))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(merged)), nil
	}
	req.ContentLength = int64(len(merged))

	return c.next.Do(req)
}

// get returns the object that the update request addresses. Secrets come back
// masked as "***", which Casdoor reads as unchanged in an update.
func (c unknownFieldKeeper) get(update *http.Request, path string) (json.RawMessage, error) {
	req := update.Clone(update.Context())
	req.Method = http.MethodGet
	req.URL.Path = path
	req.URL.RawPath = ""
	req.Body, req.GetBody, req.ContentLength = nil, nil, 0

	resp, err := c.next.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var result struct {
		Status string          `json:"status"`
		Msg    string          `json:"msg"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("status %s: %w", resp.Status, err)
	}
	if result.Status != "ok" {
		return nil, fmt.Errorf("status %s: %s", resp.Status, result.Msg)
	}

	return result.Data, nil
}

// nestedListKeys lists the nested lists whose entries may have fields the SDK
// does not know, such as skipMfa of a sign-in method, with the fields that
// identify an entry. Lists with omitempty fields in the SDK must not be added:
// a cleared field would look like an unknown one.
var nestedListKeys = map[string][]string{
	"accountItems":    {"name"},
	"addresses":       {"tag"},
	"faceIds":         {"name"},
	"headers":         {"name"},
	"managedAccounts": {"application", "username"},
	"mfaAccounts":     {"accountName", "issuer"},
	"mfaItems":        {"name"},
	"providers":       {"name"},
	"samlAttributes":  {"name"},
	"scopes":          {"name"},
	"signinItems":     {"name"},
	"signinMethods":   {"name"},
	"signupItems":     {"name"},
	"tableColumns":    {"name"},
	"tokenAttributes": {"name"},
}

// mergeObjects returns the JSON object current with the fields of update set.
func mergeObjects(current, update []byte) ([]byte, error) {
	var merged, fields map[string]json.RawMessage
	if err := json.Unmarshal(current, &merged); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(update, &fields); err != nil {
		return nil, err
	}
	if merged == nil {
		return update, nil
	}

	for list, keys := range nestedListKeys {
		// Other types under the same name, such as a product's list of
		// provider names, are taken from the update as they are.
		var currentItems, items []map[string]json.RawMessage
		if json.Unmarshal(merged[list], &currentItems) != nil || json.Unmarshal(fields[list], &items) != nil {
			continue
		}
		data, err := json.Marshal(mergeItems(currentItems, items, keys, list == "providers"))
		if err != nil {
			return nil, err
		}
		fields[list] = data
	}
	maps.Copy(merged, fields)

	return json.Marshal(merged)
}

// mergeItems returns the entries of an updated list, each with the fields that
// only the current entry with the same key has. Several entries with one key
// keep only what they agree on, as in listItems.
func mergeItems(current, update []map[string]json.RawMessage, keys []string, shared bool) []map[string]json.RawMessage {
	itemKey := func(item map[string]json.RawMessage) string {
		var key strings.Builder
		for _, field := range keys {
			key.Write(item[field])
			key.WriteByte(0)
		}

		return key.String()
	}
	byKey := make(map[string][]map[string]json.RawMessage, len(current))
	for _, item := range current {
		byKey[itemKey(item)] = append(byKey[itemKey(item)], item)
	}
	planned := make(map[string]int, len(update))
	for _, item := range update {
		planned[itemKey(item)]++
	}

	for _, item := range update {
		same := byKey[itemKey(item)]
		if item == nil || len(same) == 0 || planned[itemKey(item)] > len(same) && !shared {
			continue
		}
		for field, value := range same[0] {
			_, known := item[field]
			differs := slices.ContainsFunc(same, func(other map[string]json.RawMessage) bool {
				return !bytes.Equal(other[field], value)
			})
			if !known && !differs {
				item[field] = value
			}
		}
	}

	return update
}
