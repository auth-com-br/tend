package mcpserve

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// pictures is a server one of whose tools answers with an image.
type pictures struct{}

func (pictures) Info() (string, string) { return "pictures", "" }
func (pictures) List() []map[string]any { return []map[string]any{{"name": "look"}} }
func (pictures) Call(string, map[string]any) (string, error) {
	return "", nil
}
func (pictures) CallImages(name string, _ map[string]any) (string, []Image, error) {
	return "a photo of the panel", []Image{{Data: []byte("\\x89PNG…"), MimeType: "image/png"}}, nil
}

// TestAToolAnswersWithAnImageTheAgentSees: a tool of an ImageTools server
// answers with its text and its images, each as MCP image content — what a
// model with vision is shown. If it regresses, an agent is told a customer
// sent a photo and cannot see it.
func TestAToolAnswersWithAnImageTheAgentSees(t *testing.T) {
	var out bytes.Buffer
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"look","arguments":{}}}` + "\n"
	if err := ServeTools(pictures{}, "test", strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Result struct {
			Content []map[string]string `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("%v: %s", err, out.Bytes())
	}
	c := resp.Result.Content
	if len(c) != 2 || c[0]["type"] != "text" || c[0]["text"] != "a photo of the panel" {
		t.Fatalf("content = %+v", c)
	}
	if c[1]["type"] != "image" || c[1]["mimeType"] != "image/png" || c[1]["data"] != base64.StdEncoding.EncodeToString([]byte("\\x89PNG…")) {
		t.Errorf("the image = %+v", c[1])
	}
}
