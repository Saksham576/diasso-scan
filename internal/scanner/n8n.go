package scanner

import (
	"encoding/json"
	"strconv"
	"strings"
)

// n8nVendors: the nodes of n8n's two own packages that call an AI vendor of the
// table, by the name after the package (n8n-io/n8n, read 2026-12-30, with the
// nodes it has since removed: exports keep them). Azure and Bedrock nodes have
// their own rows. ponytail: community packages and vendors without a row are left out.
var n8nVendors = map[string]string{
	"openAi": "openai", "openAiAssistant": "openai", "lmOpenAi": "openai", "lmChatOpenAi": "openai", "embeddingsOpenAi": "openai",
	"lmChatAzureOpenAi": "azure-openai", "embeddingsAzureOpenAi": "azure-openai",
	"anthropic": "anthropic", "lmChatAnthropic": "anthropic",
	"lmChatAwsBedrock": "bedrock", "embeddingsAwsBedrock": "bedrock",
	"googleGemini": "google-gemini", "lmChatGoogleGemini": "google-gemini", "embeddingsGoogleGemini": "google-gemini",
	"lmGooglePalm": "google-gemini", "lmChatGooglePalm": "google-gemini", "embeddingsGooglePalm": "google-gemini",
	"lmChatGoogleVertex": "google-vertex", "embeddingsGoogleVertex": "google-vertex",
	"mistralAi": "mistral", "lmChatMistralCloud": "mistral", "embeddingsMistralCloud": "mistral",
	"lmCohere": "cohere", "lmChatCohere": "cohere", "embeddingsCohere": "cohere", "rerankerCohere": "cohere",
	"lmOpenHuggingFaceInference": "huggingface", "embeddingsHuggingFaceInference": "huggingface",
	"alibabaCloud": "dashscope", "lmChatAlibabaCloud": "dashscope", "minimax": "minimax", "lmChatMinimax": "minimax",
	"moonshot": "moonshot", "lmChatMoonshot": "moonshot", "lmChatNvidia": "nvidia", "embeddingsNvidia": "nvidia",
	"lmChatDatabricks": "databricks", "embeddingsDatabricks": "databricks",
	"lmChatDeepSeek": "deepseek", "lmChatGroq": "groq", "lmChatXAiGrok": "xai", "perplexity": "perplexity",
	"lmChatOpenRouter": "openrouter", "lmChatVercelAiGateway": "vercel-ai-gateway",
	"ollama": "ollama", "lmOllama": "ollama", "lmChatOllama": "ollama", "embeddingsOllama": "ollama",
	"customModelEndpoint": configEndpoint, "lmChatCustomEndpoint": configEndpoint, // the address is in the credential
	"vectorStorePinecone": "pinecone", "vectorStorePineconeInsert": "pinecone", "vectorStorePineconeLoad": "pinecone",
	"vectorStoreSupabase": "supabase", "vectorStoreSupabaseInsert": "supabase", "vectorStoreSupabaseLoad": "supabase",
	"vectorStoreQdrant": "qdrant", "vectorStoreWeaviate": "weaviate", "vectorStoreMilvus": "milvus", "vectorStoreChromaDB": "chroma-cloud",
	"vectorStoreMongoDBAtlas": "mongodb-atlas", "vectorStoreAzureAISearch": "azure-search", "vectorStorePGVector": "pgvector",
	"toolSerpApi": "serpapi", "jinaAi": "jina", "deepL": "deepl", "googleTranslate": "google-translate",
	"awsTranscribe": "transcribe", "awsTextract": "textract", "awsRekognition": "rekognition",
}

// n8nName: the node's name when its type is from one of n8n's own packages.
func n8nName(typ string) (string, bool) {
	name, ok := strings.CutPrefix(typ, "@n8n/n8n-nodes-langchain.")
	if !ok {
		name, ok = strings.CutPrefix(typ, "n8n-nodes-base.")
	}
	if n8nVendors[name] == "" { // perplexityTool: the same node handed to an agent
		name = strings.TrimSuffix(name, "Tool")
	}
	return name, ok
}

// n8nNodes reads an n8n workflow export (a JSON object with nodes and
// connections, or a list of them) as JSON: exports are often one long line,
// which the line rules skip. A disabled node never runs, so it is no evidence,
// like a comment. Node names and credentials are the user's text: never read.
func (s *fileScan) n8nNodes() {
	if !s.jsonFile {
		return
	}
	text := strings.Join(s.raw, "\n")
	if !strings.Contains(text, "n8n-nodes-") {
		return
	}
	var flows []json.RawMessage
	if json.Unmarshal([]byte(text), &flows) != nil {
		flows = []json.RawMessage{json.RawMessage(text)}
	}
	at := 0
	for _, flow := range flows {
		var w struct {
			Nodes       []json.RawMessage
			Connections map[string]any
		}
		if json.Unmarshal(flow, &w) != nil || w.Connections == nil {
			continue
		}
		for _, raw := range w.Nodes {
			var n map[string]any
			if json.Unmarshal(raw, &n) != nil {
				continue
			}
			typ, _ := n["type"].(string)
			params, isNode := n["parameters"].(map[string]any)
			name, ok := n8nName(typ)
			if !ok || !isNode {
				continue
			}
			at += max(0, strings.Index(text[at:], string(raw)))
			first := strings.Count(text[:at], "\n")
			if s.n8nLines == nil {
				s.n8nLines = map[int]bool{}
			}
			off, vendor := n["disabled"] == true, n8nVendors[name] != ""
			for i := range strings.Count(string(raw), "\n") + 1 {
				if _, seen := s.n8nLines[first+i]; !seen || off || vendor {
					s.n8nLines[first+i] = !off && !vendor
				}
			}
			if vendor && !off {
				typeAt := max(0, strings.Index(string(raw), `"`+typ+`"`))
				s.add(n8nCall(Finding{File: s.rel, Line: first + strings.Count(string(raw[:typeAt]), "\n") + 1}, name, params))
			}
			at += len(raw)
		}
	}
}

// n8nCall is the finding for one node: the vendor its type names, or the
// address in its own base URL option, and the model if the node names one.
func n8nCall(f Finding, name string, params map[string]any) Finding {
	f.Kind, f.Provider, f.Match, f.named = "call", n8nVendors[name], "n8n node "+name, true
	switch {
	case strings.HasPrefix(name, "lm"):
		f.Purpose = "chat / text generation"
	case strings.HasPrefix(name, "embeddings"):
		f.Purpose = "embeddings"
	case strings.HasPrefix(name, "reranker"):
		f.Purpose = "reranking"
	}
	opts, _ := params["options"].(map[string]any)
	base := n8nValue(opts["baseURL"]) + n8nValue(opts["endpointUrl"])
	if strings.Contains(base, "{{") {
		sdkRedirect(&f, "baseURL: config")
	} else if base != "" {
		sdkRedirect(&f, "baseURL: "+strconv.Quote(userinfoRe.ReplaceAllString(base, "$1")))
	}
	model := ""
	for _, k := range []string{"model", "modelId", "modelName", "chatModel", "imageModel", "decisionModel"} {
		if model == "" {
			model = n8nValue(params[k])
		}
	}
	// Without a model, n8n uses the default of that node version: not in the file, so not named.
	if strings.Contains(model, "{{") {
		f.Match += ", model set by an expression"
	} else if m, ok := classifyModel(strings.TrimPrefix(model, "models/")); ok {
		f.Model = m.Match
		// A model that OpenAI or Anthropic does not serve: the credential, which
		// is not in the export, holds another address.
		if id := f.Provider; base == "" && (id == "openai" || id == "anthropic") && (m.family != id || m.routed) {
			f.Provider, f.Match = configEndpoint, f.Match+" base URL set by its credential"
		}
	}
	// Placed by resolve like any call. It never says where the repo's code sends its own calls.
	f.cands, f.Provider = []string{f.Provider}, ""
	return f
}

// n8nValue: a parameter's text, plain or in a resource locator ({"__rl": true,
// "value": ...}). "=" starts an expression; one without {{ }} is fixed text.
func n8nValue(v any) string {
	if rl, ok := v.(map[string]any); ok {
		v = rl["value"]
	}
	t, _ := v.(string)
	return strings.TrimSpace(strings.TrimPrefix(t, "="))
}
