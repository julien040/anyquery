# Floo

A plugin to explore your apps and deploys on Floo.

Floo lets you build and run production web apps with your agent: hosting, Postgres, auth, scheduled jobs and storage, all managed through an API and an MCP server. See [https://getfloo.com/docs/guides/mcp](https://getfloo.com/docs/guides/mcp) for the platform docs.

## Setup

```bash
anyquery install floo
```

Once done, anyquery will ask you to authenticate with Floo. Paste a Floo API key (the same key used as the `FLOO_KEY` bearer token for the Floo API). Create one in your Floo account settings.

If you have multiple accounts, you can create multiple profiles with `anyquery profile new default floo`.

## Tables

### floo_apps

| Column index | Column name      | type |
| ------------ | ---------------- | ---- |
| 0            | app_id           | TEXT |
| 1            | name             | TEXT |
| 2            | org_id           | TEXT |
| 3            | status           | TEXT |
| 4            | effective_status | TEXT |
| 5            | runtime_status   | TEXT |
| 6            | deploy_status    | TEXT |
| 7            | url              | TEXT |
| 8            | health_status    | TEXT |
| 9            | created_at       | TEXT |
| 10           | updated_at       | TEXT |

### floo_deploys

You can filter by app_id. For example, `SELECT * FROM floo_deploys('app_123')`. This argument is also available as the column `app_id` and can be used in the WHERE clause.

| Column index | Column name  | type    |
| ------------ | ------------ | ------- |
| 0            | id           | TEXT    |
| 1            | status       | TEXT    |
| 2            | framework    | TEXT    |
| 3            | url          | TEXT    |
| 4            | commit_sha   | TEXT    |
| 5            | github_ref   | TEXT    |
| 6            | triggered_by | TEXT    |
| 7            | target_env   | TEXT    |
| 8            | created_at   | TEXT    |
| 9            | updated_at   | TEXT    |
| 10           | started_at   | TEXT    |
| 11           | finished_at  | TEXT    |
| 12           | duration_ms  | INTEGER |

## Caveats

- The plugin is read-only and does not support creating or updating apps or deploys.
- The plugin does not cache results. Each query calls the Floo API (`GET /v1/apps` and `GET /v1/apps/{app_id}/deploys`) directly.
