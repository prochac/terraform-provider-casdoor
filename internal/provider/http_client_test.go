// Copyright (c) HashiCorp, Inc.

package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
)

func TestUnknownFieldKeeper(t *testing.T) {
	t.Parallel()

	getResponse := `{"status":"ok","data":{"owner":"admin","name":"my app","displayName":"Old","tags":["a"],"futureField":{"on":true,"n":12345678901234567}}}`
	var posted map[string]json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.URL.Query().Get("id"); id != "admin/my app" {
			t.Errorf("%s %s: id = %q", r.Method, r.URL.Path, id)
		}
		if _, _, ok := r.BasicAuth(); !ok {
			t.Errorf("%s %s: not authenticated", r.Method, r.URL.Path)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /sub/api/get-application":
			_, _ = io.WriteString(w, getResponse)
		case "POST /sub/api/update-application":
			if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
				t.Errorf("decoding the update: %v", err)
			}
			_, _ = io.WriteString(w, `{"status":"ok","data":"Affected"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	client := casdoorsdk.NewClient(server.URL+"/sub", "id", "secret", "", "built-in", "app-built-in")
	app := &casdoorsdk.Application{Owner: "admin", Name: "my app", DisplayName: "New"}

	ok, err := client.UpdateApplication(app)
	if err != nil || !ok {
		t.Fatalf("UpdateApplication: ok=%t err=%v", ok, err)
	}
	for field, want := range map[string]string{
		"futureField": `{"on":true,"n":12345678901234567}`, // unknown to the SDK: kept
		"displayName": `"New"`,
		"tags":        `null`, // known to the SDK: cleared as requested
	} {
		if got := string(posted[field]); got != want {
			t.Errorf("%s = %s, want %s", field, got, want)
		}
	}

	// Without the current object the update could only reset fields.
	posted = nil
	getResponse = `{"status":"error","msg":"try later"}`
	if ok, err := client.UpdateApplication(app); err == nil || ok || posted != nil {
		t.Errorf("update after a failed read: ok=%t err=%v posted=%v", ok, err, posted)
	}
}
