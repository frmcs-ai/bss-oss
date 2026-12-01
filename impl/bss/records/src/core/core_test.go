package core

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

func TestRegistriesCrudAndValidation(t *testing.T) {
	ts := httptest.NewServer(Router(events.New("", "records", time.Second, nil)))
	defer ts.Close()

	// Party requires givenName+familyName.
	resp, err := http.Post(ts.URL+"/tmf-api/party/v4/individual", "application/json",
		bytes.NewReader([]byte(`{"givenName":"Ada"}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("missing familyName: %d", resp.StatusCode)
	}
	resp, _ = http.Post(ts.URL+"/tmf-api/party/v4/individual", "application/json",
		bytes.NewReader([]byte(`{"givenName":"Ada","familyName":"Lovelace"}`)))
	var party map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&party)
	resp.Body.Close()
	if resp.StatusCode != 201 || party["href"] == "" {
		t.Fatalf("party create: %d %v", resp.StatusCode, party)
	}

	// Account referencing the party; filter finds it.
	resp, _ = http.Post(ts.URL+"/tmf-api/accountManagement/v4/billingAccount", "application/json",
		bytes.NewReader([]byte(`{"name":"main","relatedParty":"`+party["id"].(string)+`"}`)))
	resp.Body.Close()
	lr, _ := http.Get(ts.URL + "/tmf-api/accountManagement/v4/billingAccount?relatedParty=" + party["id"].(string))
	var accts []map[string]interface{}
	_ = json.NewDecoder(lr.Body).Decode(&accts)
	lr.Body.Close()
	if len(accts) != 1 {
		t.Fatalf("filtered account list: %d", len(accts))
	}

	// Patch keeps id/href immutable.
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/tmf-api/party/v4/individual/"+party["id"].(string),
		bytes.NewReader([]byte(`{"id":"hacked","givenName":"Augusta"}`)))
	pr, _ := http.DefaultClient.Do(req)
	var patched map[string]interface{}
	_ = json.NewDecoder(pr.Body).Decode(&patched)
	pr.Body.Close()
	if patched["id"] != party["id"] || patched["givenName"] != "Augusta" {
		t.Fatalf("patch semantics wrong: %v", patched)
	}
}
