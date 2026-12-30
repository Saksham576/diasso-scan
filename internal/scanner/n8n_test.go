package scanner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// n8nExport builds a workflow export as n8n writes it, two-space indented.
func n8nExport(nodes ...string) string {
	var b bytes.Buffer
	json.Indent(&b, []byte(`{"name":"Support bot","nodes":[`+strings.Join(nodes, ",")+`],"pinData":{"Start":[{"json":{"model":"gpt-4o-mini"}}]},"connections":{"Start":{"main":[[{"node":"A","type":"main","index":0}]]}},"active":false}`), "", "  ")
	return b.String()
}

// n8nNode is one node; extra holds more keys (`,"disabled":true`).
func n8nNode(typ, params, extra string) string {
	return `{"parameters":` + params + `,"id":"n-1","name":"Acme private node","type":"` + typ + `","typeVersion":1.2,"position":[0,0],"credentials":{"openAiApi":{"id":"FAKEcredID123","name":"Acme secret account"}}` + extra + `}`
}

const (
	n8nChat  = "@n8n/n8n-nodes-langchain.lmChatOpenAi"
	n8nGPT4o = `{"model":{"__rl":true,"value":"gpt-4o","mode":"list","cachedResultName":"gpt-4o"},"options":{}}`
)

// n8nRows: "line provider model" of every AI call.
func n8nRows(inv *Inventory) (out []string) {
	for _, f := range inv.Findings {
		if f.Kind == "call" {
			out = append(out, strings.TrimSpace(fmt.Sprintf("%d %s %s", f.Line, f.Provider, f.Model)))
		}
	}
	return out
}

func TestN8nWorkflow(t *testing.T) {
	cases := []struct {
		name  string
		nodes []string
		want  []string // for the export minified to line 1
	}{
		{"model locator", []string{n8nNode(n8nChat, n8nGPT4o, "")}, []string{"1 openai gpt-4o"}},
		{"two models on one line", []string{n8nNode(n8nChat, n8nGPT4o, ""), n8nNode(n8nChat, `{"model":"gpt-4.1"}`, "")}, []string{"1 openai gpt-4o", "1 openai gpt-4.1"}},
		{"string model", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatAnthropic", `{"model":"claude-sonnet-4-20250514"}`, "")}, []string{"1 anthropic claude-sonnet-4-20250514"}},
		{"old OpenAI node", []string{n8nNode("n8n-nodes-base.openAi", `{"resource":"chat","chatModel":"gpt-4"}`, "")}, []string{"1 openai gpt-4"}},
		{"models/ prefix", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatGoogleGemini", `{"modelName":"models/gemini-2.0-flash"}`, "")}, []string{"1 google-gemini gemini-2.0-flash"}},
		{"given to an agent as a tool", []string{n8nNode("n8n-nodes-base.perplexityTool", `{"model":"sonar-pro"}`, "")}, []string{"1 perplexity sonar-pro"}},
		{"default model", []string{n8nNode(n8nChat, `{"options":{}}`, "")}, []string{"1 openai"}},
		{"expression model", []string{n8nNode(n8nChat, `{"model":"={{ $json.model || 'gpt-4o' }}"}`, "")}, []string{"1 openai"}},
		{"fixed text in expression mode", []string{n8nNode(n8nChat, `{"model":{"__rl":true,"mode":"id","value":"=gpt-4o"}}`, "")}, []string{"1 openai gpt-4o"}},
		{"disabled", []string{n8nNode(n8nChat, n8nGPT4o, `,"disabled":true`)}, nil},
		{"base URL of another vendor", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"https://openrouter.ai/api/v1"}}`, "")}, []string{"1 openrouter gpt-4o"}},
		{"base URL of an unknown host", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"https://user:pw`+"@"+`llm.acme.example/v1"}}`, "")}, []string{"1 endpoint:llm.acme.example gpt-4o"}},
		{"base URL on this machine", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"http://localhost:8000/v1"}}`, "")}, []string{"1 local gpt-4o"}},
		{"base URL expression", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"={{ $env.LLM_URL }}"}}`, "")}, []string{"1 " + configEndpoint + " gpt-4o"}},
		{"OpenAI's own base URL", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"https://api.openai.com/v1"}}`, "")}, []string{"1 openai gpt-4o"}},
		{"another maker's model", []string{n8nNode(n8nChat, `{"model":"deepseek-chat"}`, "")}, []string{"1 " + configEndpoint + " deepseek-chat"}},
		{"Azure", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatAzureOpenAi", `{"model":"gpt-4o"}`, "")}, []string{"1 azure-openai gpt-4o"}},
		{"Bedrock", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatAwsBedrock", `{"model":"anthropic.claude-3-haiku-20240307-v1:0"}`, "")}, []string{"1 bedrock anthropic.claude-3-haiku-20240307-v1:0"}},
		{"Ollama", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatOllama", `{"model":"llama3.2"}`, "")}, []string{"1 ollama"}},
		{"unknown text is no model", []string{n8nNode(n8nChat, `{"model":"Acme private model"}`, "")}, []string{"1 openai"}},
		{"no AI node", []string{n8nNode("n8n-nodes-base.set", `{"note":"@n8n/n8n-nodes-langchain.lmChatOpenAi"}`, "")}, nil},
	}
	for _, c := range cases {
		var min bytes.Buffer
		json.Compact(&min, []byte(n8nExport(c.nodes...)))
		for _, body := range []string{min.String(), "[" + min.String() + "]"} { // one workflow, and n8n's list of all workflows
			inv, out := scanTree(t, map[string]string{"flows/bot.json": body})
			got := n8nRows(inv)
			slices.Sort(got)
			slices.Sort(c.want)
			if !slices.Equal(got, c.want) {
				t.Errorf("%s: calls %q, want %q", c.name, got, c.want)
			}
			for _, secret := range []string{"FAKEcredID123", "Acme", "user:pw"} {
				if strings.Contains(out, secret) {
					t.Errorf("%s: the report shows %q", c.name, secret)
				}
			}
			for _, p := range inv.Providers {
				if (p.Shutdowns != nil) != (p.Subprocessor && (p.ID == "openai" || p.ID == "anthropic" || p.ID == "google-gemini") && len(p.Models) > 0) {
					t.Errorf("%s: %s models %v have end dates %v", c.name, p.ID, p.Models, p.Shutdowns)
				}
			}
		}
	}
}

// An indented export: the node's own line, and no model id read twice or from
// a disabled node, another vendor's node or pinned output.
func TestN8nWorkflowLines(t *testing.T) {
	body := n8nExport(n8nNode("n8n-nodes-base.set", `{}`, ""), n8nNode(n8nChat, n8nGPT4o, ""),
		n8nNode(n8nChat, `{"model":"gpt-4.1"}`, `,"disabled":true`),
		n8nNode("n8n-nodes-base.httpRequest", `{"url":"https://api.openai.com/v1/audio/transcriptions","model":"whisper-1"}`, `,"disabled":true`), n8nNode("@n8n/n8n-nodes-langchain.lmChatAzureOpenAi", `{"model":"gpt-4"}`, ""))
	inv, _ := scanTree(t, map[string]string{"flows/bot.json": body})
	line := func(s string) int { return strings.Count(body[:strings.Index(body, s)], "\n") + 1 }
	want := []string{fmt.Sprint(line(n8nChat), " openai gpt-4o"), fmt.Sprint(line("@n8n/n8n-nodes-langchain.lmChatAzureOpenAi"), " azure-openai gpt-4")}
	if got := n8nRows(inv); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if p := providerOf(inv, "openai"); p == nil || !p.Subprocessor || !slices.Equal(p.Models, []string{"gpt-4o"}) || len(p.Shutdowns) != 1 {
		t.Errorf("openai = %+v", p)
	}
}

// JSON that names a node type but is no workflow export reads as before.
func TestN8nNotAWorkflow(t *testing.T) {
	node := n8nNode(n8nChat, n8nGPT4o, "")
	for name, body := range map[string]string{
		"node list only":   `{"nodes":[` + node + `]}`,
		"no nodes":         `{"connections":{},"supported":["` + n8nChat + `"]}`,
		"other graph":      `{"connections":{},"nodes":[{"type":"llm","data":{"use":"` + n8nChat + `"}}]}`,
		"type without use": `{"connections":{},"nodes":[{"type":"` + n8nChat + `","label":"OpenAI"}]}`,
	} {
		if inv, _ := scanTree(t, map[string]string{"data/x.json": body}); len(n8nRows(inv)) != 0 {
			t.Errorf("%s: calls %q", name, n8nRows(inv))
		}
	}
}

func TestN8nVendorsInTable(t *testing.T) {
	for name, id := range n8nVendors {
		if byID[id] == nil && id != configEndpoint {
			t.Errorf("%s: no provider %q", name, id)
		}
	}
}

// A workflow next to code says nothing about where the code's own calls go.
func TestN8nLeavesCodeAlone(t *testing.T) {
	code := map[string]string{"app.py": "def ask(client):\n    return client.chat.completions.create(model=pick())\n"}
	before, _ := scanTree(t, code)
	code["flows/bot.json"] = n8nExport(n8nNode("@n8n/n8n-nodes-langchain.lmChatOpenRouter", `{"model":"openai/gpt-4o"}`, ""))
	after, _ := scanTree(t, code)
	var rest []Finding
	for _, f := range after.Findings {
		if f.File == "app.py" {
			rest = append(rest, f)
		}
	}
	if len(rest) != len(before.Findings) {
		t.Errorf("app.py: %+v, before %+v", rest, before.Findings)
	}
	if tierOf(after, "openrouter") != TierCalled {
		t.Error("openrouter is not called")
	}
}
