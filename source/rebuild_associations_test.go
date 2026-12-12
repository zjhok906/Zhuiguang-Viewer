package main

import (
	"bytes"
	"net/http/httptest"
	"testing"
)

type testAssociator struct {
	writes, opens int
	current       []string
}

func (a *testAssociator) state() (rebuildAssociationState, error) {
	return associationState(true, "C:\\viewer.exe", a.current, false), nil
}
func (a *testAssociator) set(xs []string) error { a.writes++; a.current = xs; return nil }
func (a *testAssociator) settings() error       { a.opens++; return nil }
func TestAssociationsOnlyWhenUserApplies(t *testing.T) {
	a := &testAssociator{}
	host := "127.0.0.1:7770"
	call := func(method, body, origin string, want int) {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+"/abc/api/associations", bytes.NewBufferString(body))
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		serveRebuildAssociation(w, r, "http://"+host, a)
		if w.Code != want {
			t.Fatalf("%s %s %d %s", method, body, w.Code, w.Body)
		}
	}
	call("GET", "", "", 200)
	call("POST", `{"action":"apply","types":[".jpg"]}`, "", 403)
	call("POST", `{"action":"apply","types":[".exe"]}`, "http://"+host, 400)
	if a.writes != 0 {
		t.Fatal("read or invalid request changed file association")
	}
	call("POST", `{"action":"apply","types":[".jpg",".psd",".jpg"]}`, "http://"+host, 200)
	if a.writes != 1 || len(a.current) != 2 {
		t.Fatal("unexpected writes or format set", a.writes, a.current)
	}
	call("POST", `{"action":"settings"}`, "http://"+host, 200)
	if a.writes != 1 || a.opens != 1 {
		t.Fatal("opening system settings changed association")
	}
}
