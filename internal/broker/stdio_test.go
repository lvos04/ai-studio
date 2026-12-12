package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestGeslotenContract(t *testing.T) {
	if len(Catalog()) != 9 {
		t.Fatal("contract onvolledig")
	}
	for _, in := range []string{
		`{}`, `null`, `{"job_id":"111111111111111111111111","timeout":6}`,
		`{"job_id":"111111111111111111111111","timeout":-1}`, `{"job_id":"111111111111111111111111","timeout":null}`,
		`{"job_id":"111111111111111111111111","timeout":"3"}`, `{"job_id":"111111111111111111111111","timeout":3,"project":true}`,
		`{"job_id":"111111111111111111111111","timeout":3,"timeout":1}`, `{"job_id":"invalid","timeout":1}`, `{"job_id":"111111111111111111111111","timeout":0.1}`,
	} {
		if _, ok := Validate("wait_job", json.RawMessage(in)); ok {
			t.Errorf("invoer ten onrechte geldig %s", in)
		}
	}
	for _, name := range []string{"write_secret", "host_shell", "create_vm", "deploy_production", "unknown"} {
		if Known(name) {
			t.Error("onverwacht gereedschap")
		}
	}
	if _, ok := Validate("wait_job", json.RawMessage(`{"job_id":"111111111111111111111111","timeout":0}`)); !ok {
		t.Error("geldige opdracht geweigerd")
	}
}
func TestProtocolEnGrenzen(t *testing.T) {
	in := `{
{"jsonrpc":"1.0","method":"ping","id":9}
{"jsonrpc":"2.0","id":1,"method":"tools/list"}
{"jsonrpc":"2.0","id":2,"method":"initialize","params":{}}
{"jsonrpc":"2.0","method":"initialize","id":3,"params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"proef","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":4,"method":"ping"}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"ongegrond","arguments":{}}}
{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_job","arguments":{}}}
{"jsonrpc":"2.0","id":7,"method":"bestanden/verwijder"}
{"jsonrpc":"2.0","id":null,"method":"tools/list"}
`
	out := bytes.Buffer{}
	called := 0
	e := Serve(context.Background(), strings.NewReader(in), &out, func(context.Context, string, json.RawMessage, string) (map[string]any, error) {
		called++
		return nil, refused
	})
	lines := bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n"))
	if e != nil || len(lines) != 10 || called != 1 {
		t.Fatal(e, len(lines), called)
	}
	for i, want := range []string{"-32700", "-32600", "-32002", "-32602", "protocolVersion", "result", "-32602", `"isError":true`, "-32601", "-32600"} {
		if !json.Valid(lines[i]) || !strings.Contains(string(lines[i]), want) {
			t.Fatalf("regel %d verwacht %s", i, want)
		}
	}
	if Serve(context.Background(), strings.NewReader(strings.Repeat("x", 32769)), &out, nil) == nil {
		t.Error("te groot bericht aanvaard")
	}
}
