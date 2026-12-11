package golang

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// HTTPTool returns a ToolFunc that executes a Query by GETting url
// with the standard library only (no API key, no third-party
// dependency): the response body is decoded as JSON, and a top-level
// array is wrapped as {"rows": [...]} so the usual
// Query("tool", args, {rows: [...]}) shape works directly; a JSON
// object is returned as the tool result object. Field names in the
// payload must match the program's member accesses (for example the
// GitHub API's name/stargazers_count/forks_count).
//
// HTTP or decode failures panic with the underlying error: the
// engine's tool boundary recovers it as a runtime error and the
// query falls back to its declared defaults, so a flaky endpoint
// degrades to the same data the program declared offline.
func HTTPTool(url string) ToolFunc {
	return HTTPToolClient(http.DefaultClient, url)
}

// HTTPToolClient is HTTPTool with a caller-supplied client (custom
// transports, timeouts, or httptest servers in tests).
func HTTPToolClient(client *http.Client, url string) ToolFunc {
	if client == nil {
		client = http.DefaultClient
	}
	return func(name string, args *Object) any {
		return fetchJSONValue(client, url, name)
	}
}

// fetchJSONValue GETs url, decodes the JSON body, and wraps a
// top-level array as {"rows": [...]}. Errors panic (the tool
// boundary recovers them as runtime errors with query fallback).
func fetchJSONValue(client *http.Client, url, toolName string) any {
	req, rerr := http.NewRequest(http.MethodGet, url, nil)
	if rerr != nil {
		panic(fmt.Errorf("http tool %s: %w", toolName, rerr))
	}
	// Several zero-key APIs (notably GitHub) reject Go's default
	// User-Agent; always send an explicit one.
	req.Header.Set("User-Agent", "go-lang/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		panic(fmt.Errorf("http tool %s: %w", toolName, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		panic(fmt.Errorf("http tool %s: %s", toolName, resp.Status))
	}
	var decoded any
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		panic(fmt.Errorf("http tool %s: decode: %w", toolName, err))
	}
	if arr, ok := decoded.([]any); ok {
		o := NewObject()
		o.Set("rows", toObjectValue(arr))
		return o
	}
	return toObjectValue(decoded)
}

// EndpointTool returns a ToolFunc whose URL is built from the
// evaluated Query arguments, so one registration serves many
// resources (for example one GitHub user per call).
func EndpointTool(client *http.Client, build func(args *Object) string) ToolFunc {
	if client == nil {
		client = http.DefaultClient
	}
	return func(name string, args *Object) any {
		return fetchJSONValue(client, build(args), name)
	}
}

func argString(args *Object, name string) string {
	if args == nil {
		return ""
	}
	v, ok := args.Get(name)
	if !ok {
		return ""
	}
	return jsString(v)
}

func argFloat(args *Object, name string) (float64, bool) {
	if args == nil {
		return 0, false
	}
	v, ok := args.Get(name)
	if !ok {
		return 0, false
	}
	f, isNum := v.(float64)
	return f, isNum
}

// BuiltinTools returns zero-API-key live tools, ready to register
// with WithTools (or the -tools CLI flag):
//
//   - github_repos: {user} -> rows of repo objects (name,
//     stargazers_count, forks_count, ...)
//   - open_meteo: {latitude, longitude} -> forecast object with
//     current_weather
//   - xkcd_latest: {} -> latest xkcd comic object
//
// Programs declare matching fallbacks, so offline runs still show
// the declared data when an endpoint is unreachable.
func BuiltinTools() map[string]ToolFunc {
	return builtinToolsBase("https://api.github.com", "https://api.open-meteo.com", "https://xkcd.com")
}

func builtinToolsBase(ghBase, meteoBase, xkcdBase string) map[string]ToolFunc {
	return map[string]ToolFunc{
		"github_repos": EndpointTool(nil, func(args *Object) string {
			user := argString(args, "user")
			if user == "" {
				panic(fmt.Errorf("github_repos: missing user arg"))
			}
			return ghBase + "/users/" + url.PathEscape(user) + "/repos?per_page=100"
		}),
		"open_meteo": EndpointTool(nil, func(args *Object) string {
			lat, ok1 := argFloat(args, "latitude")
			lon, ok2 := argFloat(args, "longitude")
			if !ok1 || !ok2 {
				panic(fmt.Errorf("open_meteo: latitude/longitude args required"))
			}
			return meteoBase + "/v1/forecast?latitude=" + strconv.FormatFloat(lat, 'f', -1, 64) +
				"&longitude=" + strconv.FormatFloat(lon, 'f', -1, 64) + "&current_weather=true"
		}),
		"xkcd_latest": EndpointTool(nil, func(args *Object) string {
			return xkcdBase + "/info.0.json"
		}),
	}
}
