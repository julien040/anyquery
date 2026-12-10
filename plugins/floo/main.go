package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/julien040/anyquery/rpc"
)

// Floo is a platform for building and running production web apps with an
// agent: hosting, Postgres, auth, scheduled jobs and storage, managed
// through its API and MCP server. This plugin exposes the apps and deploys
// of the organization the API key belongs to as SQL tables, modeled on the
// Vercel plugin (plugins/vercel).
//
// API verified against https://api.getfloo.com/openapi.json:
//   - GET /v1/apps returns {apps, total, page, per_page}
//   - GET /v1/apps/{app_id}/deploys returns {deploys, total, page, per_page, ...}
// Both endpoints take an "Authorization: Bearer <key>" header.

const apiBaseURL = "https://api.getfloo.com"
const perPage = 100

func main() {
	plugin := rpc.NewPlugin(appsCreator, deploysCreator)
	plugin.Serve()
}

func getAPIKey(conf rpc.PluginConfig) (string, error) {
	inter, ok := conf["api_key"]
	if !ok {
		return "", fmt.Errorf("missing api_key in configuration")
	}
	key, ok := inter.(string)
	if !ok {
		return "", fmt.Errorf("api_key is not a string")
	}
	return key, nil
}

func retrieveArgString(constraints rpc.QueryConstraint, columnID int) string {
	for _, c := range constraints.Columns {
		if c.ColumnID == columnID {
			switch rawVal := c.Value.(type) {
			case string:
				return rawVal
			case int64:
				return fmt.Sprintf("%d", rawVal)
			case float64:
				return fmt.Sprintf("%f", rawVal)
			}
		}
	}
	return ""
}

// get performs an authenticated GET against the Floo API and decodes the
// JSON response into out.
func get(apiKey, endpoint string, query url.Values, out interface{}) error {
	req, err := http.NewRequest("GET", apiBaseURL+endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	if query != nil {
		req.URL.RawQuery = query.Encode()
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to call the Floo API: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("failed to call the Floo API (code %s)", res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("failed to decode the Floo API response: %w", err)
	}
	return nil
}

func strOrNil(s *string) interface{} {
	if s == nil {
		return nil
	}
	return *s
}

// ---------------------------------------------------------------------------
// Types (from the Floo OpenAPI schemas AppResponse / DeployResponse)
// ---------------------------------------------------------------------------

type app struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	OrgID           string  `json:"org_id"`
	Status          string  `json:"status"`
	EffectiveStatus *string `json:"effective_status"`
	RuntimeStatus   *string `json:"runtime_status"`
	DeployStatus    *string `json:"deploy_status"`
	URL             *string `json:"url"`
	HealthStatus    *string `json:"health_status"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

type appList struct {
	Apps    []app `json:"apps"`
	Total   int   `json:"total"`
	Page    int   `json:"page"`
	PerPage int   `json:"per_page"`
}

type deploy struct {
	ID          string  `json:"id"`
	AppID       string  `json:"app_id"`
	Status      string  `json:"status"`
	Framework   *string `json:"framework"`
	URL         *string `json:"url"`
	CommitSHA   *string `json:"commit_sha"`
	GitHubRef   *string `json:"github_ref"`
	TriggeredBy string  `json:"triggered_by"`
	TargetEnv   *string `json:"target_env"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	StartedAt   *string `json:"started_at"`
	FinishedAt  *string `json:"finished_at"`
	DurationMs  *int64  `json:"duration_ms"`
}

type deployList struct {
	Deploys []deploy `json:"deploys"`
	Total   int      `json:"total"`
	Page    int      `json:"page"`
	PerPage int      `json:"per_page"`
}

// ---------------------------------------------------------------------------
// floo_apps
// ---------------------------------------------------------------------------

func appsCreator(args rpc.TableCreatorArgs) (rpc.Table, *rpc.DatabaseSchema, error) {
	apiKey, err := getAPIKey(args.UserConfig)
	if err != nil {
		return nil, nil, err
	}
	return &appsTable{apiKey: apiKey}, &rpc.DatabaseSchema{
		Columns: []rpc.DatabaseSchemaColumn{
			{Name: "app_id", Type: rpc.ColumnTypeString, Description: "The ID of the app"},
			{Name: "name", Type: rpc.ColumnTypeString, Description: "The name of the app"},
			{Name: "org_id", Type: rpc.ColumnTypeString, Description: "The ID of the organization that owns the app"},
			{Name: "status", Type: rpc.ColumnTypeString, Description: "The status of the app"},
			{Name: "effective_status", Type: rpc.ColumnTypeString, Description: "The effective status of the app"},
			{Name: "runtime_status", Type: rpc.ColumnTypeString, Description: "The runtime status of the app"},
			{Name: "deploy_status", Type: rpc.ColumnTypeString, Description: "The deploy status of the app"},
			{Name: "url", Type: rpc.ColumnTypeString, Description: "The URL where the app is served"},
			{Name: "health_status", Type: rpc.ColumnTypeString, Description: "The health status of the app"},
			{Name: "created_at", Type: rpc.ColumnTypeDateTime, Description: "The time the app was created"},
			{Name: "updated_at", Type: rpc.ColumnTypeDateTime, Description: "The time the app was last updated"},
		},
	}, nil
}

type appsTable struct {
	apiKey string
}

type appsCursor struct {
	apiKey string
	page   int
	done   bool
}

func (t *appsCursor) Query(constraints rpc.QueryConstraint) ([][]interface{}, bool, error) {
	if t.done {
		return [][]interface{}{}, true, nil
	}
	if t.page == 0 {
		t.page = 1
	}
	query := url.Values{}
	query.Set("page", fmt.Sprintf("%d", t.page))
	query.Set("per_page", fmt.Sprintf("%d", perPage))
	response := &appList{}
	if err := get(t.apiKey, "/v1/apps", query, response); err != nil {
		return nil, true, fmt.Errorf("failed to fetch apps: %w", err)
	}
	rows := [][]interface{}{}
	for _, a := range response.Apps {
		rows = append(rows, []interface{}{
			a.ID,
			a.Name,
			a.OrgID,
			a.Status,
			strOrNil(a.EffectiveStatus),
			strOrNil(a.RuntimeStatus),
			strOrNil(a.DeployStatus),
			strOrNil(a.URL),
			strOrNil(a.HealthStatus),
			a.CreatedAt,
			a.UpdatedAt,
		})
	}
	t.page++
	t.done = len(response.Apps) < perPage
	return rows, t.done, nil
}

func (t *appsTable) CreateReader() rpc.ReaderInterface {
	return &appsCursor{apiKey: t.apiKey}
}

func (t *appsTable) Close() error { return nil }

// ---------------------------------------------------------------------------
// floo_deploys
// ---------------------------------------------------------------------------

func deploysCreator(args rpc.TableCreatorArgs) (rpc.Table, *rpc.DatabaseSchema, error) {
	apiKey, err := getAPIKey(args.UserConfig)
	if err != nil {
		return nil, nil, err
	}
	return &deploysTable{apiKey: apiKey}, &rpc.DatabaseSchema{
		Columns: []rpc.DatabaseSchemaColumn{
			{Name: "app_id", Type: rpc.ColumnTypeString, IsParameter: true, Description: "The ID of the app. Can be retrieved using the apps table"},
			{Name: "id", Type: rpc.ColumnTypeString, Description: "The ID of the deploy"},
			{Name: "status", Type: rpc.ColumnTypeString, Description: "The status of the deploy"},
			{Name: "framework", Type: rpc.ColumnTypeString, Description: "The framework detected for the deploy"},
			{Name: "url", Type: rpc.ColumnTypeString, Description: "The URL to see the result of the deploy"},
			{Name: "commit_sha", Type: rpc.ColumnTypeString, Description: "The SHA of the commit that triggered the deploy, if any"},
			{Name: "github_ref", Type: rpc.ColumnTypeString, Description: "The GitHub ref that triggered the deploy, if any"},
			{Name: "triggered_by", Type: rpc.ColumnTypeString, Description: "What triggered the deploy"},
			{Name: "target_env", Type: rpc.ColumnTypeString, Description: "The environment the deploy targets"},
			{Name: "created_at", Type: rpc.ColumnTypeDateTime, Description: "The time the deploy was created"},
			{Name: "updated_at", Type: rpc.ColumnTypeDateTime, Description: "The time the deploy was last updated"},
			{Name: "started_at", Type: rpc.ColumnTypeDateTime, Description: "The time the deploy started"},
			{Name: "finished_at", Type: rpc.ColumnTypeDateTime, Description: "The time the deploy finished"},
			{Name: "duration_ms", Type: rpc.ColumnTypeInt, Description: "The duration of the deploy in milliseconds"},
		},
	}, nil
}

type deploysTable struct {
	apiKey string
}

type deploysCursor struct {
	apiKey string
	page   int
	done   bool
}

func (t *deploysCursor) Query(constraints rpc.QueryConstraint) ([][]interface{}, bool, error) {
	if t.done {
		return [][]interface{}{}, true, nil
	}
	appID := retrieveArgString(constraints, 0)
	if appID == "" {
		return nil, true, fmt.Errorf("an app_id is required: SELECT * FROM floo_deploys('app_id')")
	}
	if t.page == 0 {
		t.page = 1
	}
	query := url.Values{}
	query.Set("page", fmt.Sprintf("%d", t.page))
	query.Set("per_page", fmt.Sprintf("%d", perPage))
	response := &deployList{}
	if err := get(t.apiKey, "/v1/apps/"+url.PathEscape(appID)+"/deploys", query, response); err != nil {
		return nil, true, fmt.Errorf("failed to fetch deploys: %w", err)
	}
	rows := [][]interface{}{}
	for _, d := range response.Deploys {
		var duration interface{}
		if d.DurationMs != nil {
			duration = *d.DurationMs
		}
		rows = append(rows, []interface{}{
			d.ID,
			d.Status,
			strOrNil(d.Framework),
			strOrNil(d.URL),
			strOrNil(d.CommitSHA),
			strOrNil(d.GitHubRef),
			d.TriggeredBy,
			strOrNil(d.TargetEnv),
			d.CreatedAt,
			d.UpdatedAt,
			strOrNil(d.StartedAt),
			strOrNil(d.FinishedAt),
			duration,
		})
	}
	t.page++
	t.done = len(response.Deploys) < perPage
	return rows, t.done, nil
}

func (t *deploysTable) CreateReader() rpc.ReaderInterface {
	return &deploysCursor{apiKey: t.apiKey}
}

func (t *deploysTable) Close() error { return nil }
