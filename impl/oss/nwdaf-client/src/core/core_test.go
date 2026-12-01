package core

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

func TestSubscribeAndBridge(t *testing.T) {
	var spineGot [][]byte
	spine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		spineGot = append(spineGot, b)
		w.WriteHeader(http.StatusCreated)
	}))
	defer spine.Close()
	var subBody []byte
	nwdaf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		subBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer nwdaf.Close()

	c := New(Config{NwdafURL: nwdaf.URL, EventIDs: []string{"NF_LOAD"}, CallbackURL: "http://me/notify"},
		events.New(spine.URL, "nwdaf-client", time.Second, nil))
	if err := c.Subscribe(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(subBody, []byte("NF_LOAD")) || !bytes.Contains(subBody, []byte("http://me/notify")) {
		t.Fatalf("subscription body wrong: %s", subBody)
	}

	srv := httptest.NewServer(c.Handler())
	defer srv.Close()
	notif := []byte(`{"eventNotifications":[{"event":"NF_LOAD","nfLoadLevelInfos":[{"nfType":"AMF","nfCpuUsage":72}]}]}`)
	resp, err := http.Post(srv.URL+"/notify", "application/json", bytes.NewReader(notif))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("notify status %d", resp.StatusCode)
	}
	deadline := time.After(3 * time.Second)
	for len(spineGot) == 0 {
		select {
		case <-deadline:
			t.Fatal("nothing bridged to the spine")
		case <-time.After(25 * time.Millisecond):
		}
	}
	var ev map[string]interface{}
	_ = json.Unmarshal(spineGot[0], &ev)
	if ev["eventType"] != "NwdafAnalyticsEvent.NF_LOAD" || ev["source"] != "nwdaf-client" {
		t.Fatalf("bridged event wrong: %v", ev)
	}
}
