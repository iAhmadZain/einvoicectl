package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iAhmadZain/einvoicectl/internal/report"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
	"github.com/iAhmadZain/einvoicectl/internal/zatca"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// connect joins a client to s over the SDK's in-memory transports.
func connect(t *testing.T, s *sdk.Server) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverSide, clientSide := sdk.NewInMemoryTransports()
	ss, err := s.Connect(ctx, serverSide, nil) // the server connects first
	if err != nil {
		t.Fatal(err)
	}
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); ss.Wait() })
	return cs
}

func client(t *testing.T, allowDir string) *sdk.ClientSession {
	t.Helper()
	s, err := New(Options{Version: "test", AllowDir: allowDir})
	if err != nil {
		t.Fatal(err)
	}
	return connect(t, s)
}

func call(t *testing.T, cs *sdk.ClientSession, tool string, args map[string]any) *sdk.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return res
}

func text(res *sdk.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*sdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

// structured decodes the structured content of a successful result into v and
// returns its JSON.
func structured(t *testing.T, res *sdk.CallToolResult, v any) string {
	t.Helper()
	if res.IsError {
		t.Fatalf("error result: %s", text(res))
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestListTools(t *testing.T) {
	res, err := client(t, "").ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		for _, limit := range []string{"subset of 22 rules", "no hash or signature verification", "never submits to Fatoora, Peppol, KSeF or SDI"} {
			if !strings.Contains(tool.Description, limit) {
				t.Errorf("%s: description lacks %q", tool.Name, limit)
			}
		}
	}
	slices.Sort(names)
	if want := []string{"decode_zatca_qr", "explain_rule", "list_rules", "validate_invoice"}; !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}
}

func TestValidateInvoice(t *testing.T) {
	cs := client(t, "")

	var bad report.Report
	structured(t, call(t, cs, "validate_invoice", map[string]any{"xml": fixture(t, "bad.xml")}), &bad)
	if bad.Summary.Errors < 1 || bad.ProfileRequested != "auto" || bad.File != "" {
		t.Errorf("bad.xml: errors=%d requested=%q file=%q", bad.Summary.Errors, bad.ProfileRequested, bad.File)
	}

	var good report.Report
	res := call(t, cs, "validate_invoice", map[string]any{"xml": fixture(t, "good.xml")})
	raw := structured(t, res, &good)
	for _, want := range []string{`"findings":[]`, `"skipped":[]`} {
		if !strings.Contains(raw, want) || !strings.Contains(text(res), want) {
			t.Errorf("good.xml: missing %s in %s", want, raw)
		}
	}

	var forced report.Report
	structured(t, call(t, cs, "validate_invoice", map[string]any{"xml": fixture(t, "good.xml"), "profile": "zatca"}), &forced)
	if forced.ProfileResolved != "zatca" {
		t.Errorf("resolved = %q", forced.ProfileResolved)
	}
}

// The tool returns the CLI's report, not a reduced copy of it.
func TestValidateShapeMatchesCLI(t *testing.T) {
	doc, err := ubl.Parse([]byte(fixture(t, "bad.xml")))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := report.WriteJSON(&buf, report.New(doc, report.Options{Profile: "auto", Version: "test", Now: time.Now()})); err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &want); err != nil {
		t.Fatal(err)
	}
	structured(t, call(t, client(t, ""), "validate_invoice", map[string]any{"xml": fixture(t, "bad.xml")}), &got)
	delete(want, "generated_at")
	delete(got, "generated_at")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestValidateRejectsArguments(t *testing.T) {
	cs := client(t, "")
	for name, args := range map[string]map[string]any{
		"neither":          {},
		"both":             {"xml": "<a/>", "path": "a.xml"},
		"profile":          {"xml": "<a/>", "profile": "peppol"},
		"empty xml":        {"xml": ""},
		"not an invoice":   {"xml": "<a/>"},
		"oversize":         {"xml": strings.Repeat("a", ubl.MaxInput+1)},
		"path not enabled": {"path": "../../testdata/good.xml"},
	} {
		if res := call(t, cs, "validate_invoice", args); !res.IsError {
			t.Errorf("%s: want an error result", name)
		}
	}
}

// The handler holds the constraints by itself, without the schema.
func TestValidateHandlerEnforcesConstraints(t *testing.T) {
	h := &handlers{version: "test"}
	str := func(s string) *string { return &s }
	for name, in := range map[string]validateIn{
		"neither":  {},
		"both":     {XML: str("<a/>"), Path: str("a.xml")},
		"profile":  {XML: str("<a/>"), Profile: "peppol"},
		"oversize": {XML: str(strings.Repeat("a", ubl.MaxInput+1))},
	} {
		if _, _, err := h.validate(context.Background(), nil, in); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestAllowDir(t *testing.T) {
	root := t.TempDir()
	allowed := filepath.Join(root, "okdir")
	outside := filepath.Join(root, "okdir-not") // shares the prefix string
	good := fixture(t, "good.xml")
	for _, dir := range []string{filepath.Join(allowed, "sub"), filepath.Join(allowed, "dir.xml"), outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{
		filepath.Join(allowed, "good.xml"),
		filepath.Join(allowed, "sub", "good.XML"),
		filepath.Join(allowed, "good.txt"),
		filepath.Join(outside, "secret.xml"),
	} {
		if err := os.WriteFile(file, []byte(good), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		"escape.xml":   filepath.Join(outside, "secret.xml"),
		"escapedir":    outside,
		"disguise.xml": filepath.Join(allowed, "good.txt"),
		"inside.xml":   filepath.Join(allowed, "good.xml"),
	} {
		if err := os.Symlink(target, filepath.Join(allowed, link)); err != nil {
			t.Fatal(err)
		}
	}
	big := filepath.Join(allowed, "big.xml")
	if err := os.WriteFile(big, bytes.Repeat([]byte(" "), ubl.MaxInput+1), 0o644); err != nil {
		t.Fatal(err)
	}
	cs := client(t, allowed)
	resolved, err := filepath.EvalSymlinks(allowed)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		filepath.Join(allowed, "good.xml"),
		"good.xml", // relative to the allowed directory
		filepath.Join(allowed, "sub", "good.XML"),
		filepath.Join(allowed, "inside.xml"),
	} {
		var r report.Report
		structured(t, call(t, cs, "validate_invoice", map[string]any{"path": path}), &r)
		if !strings.HasPrefix(r.File, resolved+string(filepath.Separator)) || r.Summary.Errors != 0 {
			t.Errorf("%s: file=%q errors=%d", path, r.File, r.Summary.Errors)
		}
	}

	for _, path := range []string{
		filepath.Join(outside, "secret.xml"),
		filepath.Join(outside, "missing.xml"),
		"../okdir-not/secret.xml",
		filepath.Join(allowed, "escape.xml"),
		filepath.Join(allowed, "escapedir", "secret.xml"),
		filepath.Join(allowed, "disguise.xml"),
		filepath.Join(allowed, "good.txt"),
		filepath.Join(allowed, "dir.xml"),
		filepath.Join(allowed, "missing.xml"),
		allowed,
		"",
	} {
		res := call(t, cs, "validate_invoice", map[string]any{"path": path})
		if !res.IsError {
			t.Errorf("%q: want an error result", path)
		}
		// One message for every refusal: no paths, and no hint of what exists.
		if got := text(res); got != errPath.Error() {
			t.Errorf("%q: message = %q", path, got)
		}
	}

	if res := call(t, cs, "validate_invoice", map[string]any{"path": big}); !res.IsError || !strings.Contains(text(res), "10 MiB") {
		t.Errorf("big.xml: %s", text(res))
	}
}

func TestNewRejectsBadAllowDir(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{file, file + "-missing"} {
		if _, err := New(Options{AllowDir: dir}); err == nil {
			t.Errorf("New(%q): want an error", dir)
		}
	}
}

func TestExplainRule(t *testing.T) {
	cs := client(t, "")
	for _, id := range []string{"EINV-CO-017", "einv-p-001"} {
		var out struct {
			ID, Explanation string
		}
		structured(t, call(t, cs, "explain_rule", map[string]any{"rule_id": id}), &out)
		if !strings.EqualFold(out.ID, id) || out.Explanation == "" {
			t.Errorf("%s: %+v", id, out)
		}
	}
	for _, args := range []map[string]any{{"rule_id": "EINV-S-999"}, {"rule_id": ""}, {}} {
		if res := call(t, cs, "explain_rule", args); !res.IsError {
			t.Errorf("%v: want an error result", args)
		}
	}
}

func TestListRules(t *testing.T) {
	cs := client(t, "")
	for _, c := range []struct {
		args map[string]any
		want int
	}{
		{map[string]any{}, 22},
		{map[string]any{"family": "structure"}, 13},
		{map[string]any{"family": "arithmetic"}, 6},
		{map[string]any{"family": "qr", "implemented": true}, 3},
		{map[string]any{"implemented": false}, 0},
	} {
		var out struct{ Rules []struct{ ID string } }
		raw := structured(t, call(t, cs, "list_rules", c.args), &out)
		if len(out.Rules) != c.want || strings.Contains(raw, "null") {
			t.Errorf("%v: %d rules, want %d: %s", c.args, len(out.Rules), c.want, raw)
		}
	}
	if res := call(t, cs, "list_rules", map[string]any{"family": "vat"}); !res.IsError {
		t.Error("unknown family: want an error result")
	}
}

func TestDecodeQR(t *testing.T) {
	cs := client(t, "")
	qr, err := zatca.EncodeTLV([]zatca.Field{
		{Tag: 1, Value: "Fake\x1b[31m Seller"},
		{Tag: 6, Value: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xff}, 200)), Binary: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out qrOut
	structured(t, call(t, cs, "decode_zatca_qr", map[string]any{"qr": qr}), &out)
	if len(out.Fields) != 2 || out.Fields[0].Value != "Fake[31m Seller" || len(out.Fields[1].Value) != 268 || len(out.Findings) != 0 {
		t.Errorf("%+v", out)
	}

	raw := structured(t, call(t, cs, "decode_zatca_qr", map[string]any{"qr": "!!!"}), &out)
	if len(out.Findings) != 1 || !strings.Contains(raw, `"fields":[]`) {
		t.Errorf("malformed: %s", raw)
	}

	if res := call(t, cs, "decode_zatca_qr", map[string]any{"qr": strings.Repeat("A", maxQR+1)}); !res.IsError {
		t.Error("oversize: want an error result")
	}
}

func TestPanicBecomesErrorResult(t *testing.T) {
	var logs bytes.Buffer
	s := sdk.NewServer(&sdk.Implementation{Name: "t", Version: "0"}, nil)
	sdk.AddTool(s, &sdk.Tool{Name: "boom"}, recovered(&logs, "boom",
		func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, struct{}, error) {
			panic("secret detail")
		}))
	cs := connect(t, s)
	for range 2 { // the server survives the first panic
		res := call(t, cs, "boom", map[string]any{})
		if !res.IsError || strings.Contains(text(res), "secret") {
			t.Fatalf("IsError=%v text=%q", res.IsError, text(res))
		}
	}
	if !strings.Contains(logs.String(), "secret detail") {
		t.Errorf("panic not logged: %q", logs.String())
	}
}

// The built binary speaks JSON-RPC on stdout and nothing else.
func TestStdioSubprocess(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "einvoicectl")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/einvoicectl").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(stdout)

	send := func(msg any) {
		b, err := json.Marshal(msg) // escapes < and >, as some clients do
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stdin.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	// reply reads one line, which must be a JSON-RPC response to id. It is read
	// before stdin closes: the SDK cancels requests in flight at EOF.
	reply := func(id int) string {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v; stderr: %s", err, stderr.String())
		}
		var m struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      int             `json:"id"`
			Result  json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &m); err != nil || m.JSONRPC != "2.0" || m.ID != id || m.Result == nil {
			t.Fatalf("stray or unexpected stdout line: %q", line)
		}
		if len(line) > 300 {
			t.Logf("<- %s… (%d bytes)", line[:300], len(line))
		} else {
			t.Logf("<- %s", strings.TrimSpace(line))
		}
		return line
	}
	request := func(id int, method string, params map[string]any) {
		send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	}

	request(1, "initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "test", "version": "0"},
	})
	reply(1)
	send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	request(2, "tools/list", map[string]any{})
	if line := reply(2); !strings.Contains(line, `"validate_invoice"`) {
		t.Error("tools/list lacks validate_invoice")
	}
	request(3, "tools/call", map[string]any{"name": "validate_invoice", "arguments": map[string]any{"xml": fixture(t, "good.xml")}})
	if line := reply(3); !strings.Contains(line, `"findings":[]`) {
		t.Error("tools/call: findings is not []")
	}
	// An invoice at the size limit is a line far above the SDK's 16 MiB default.
	head, tail := fixture(t, "good.xml"), "-->"
	padded := head + "<!--" + strings.Repeat("<", ubl.MaxInput-len(head)-len("<!--")-len(tail)) + tail
	request(4, "tools/call", map[string]any{"name": "validate_invoice", "arguments": map[string]any{"xml": padded}})
	if line := reply(4); !strings.Contains(line, `"findings":[]`) {
		t.Error("10 MiB invoice was not checked")
	}

	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(lines)
	if err != nil || len(rest) != 0 {
		t.Errorf("stdout after close: %q, %v", rest, err)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("exit: %v; stderr: %s", err, stderr.String())
	}
}
