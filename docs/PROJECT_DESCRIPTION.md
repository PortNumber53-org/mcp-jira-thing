# MCP Jira Thing

## Goal

MCP Jira Thing is a hosted Model Context Protocol (MCP) server and multi-tenant control plane. It lets AI assistants and editors such as Cursor or Claude read and change Jira projects, tasks, and sprints for each user's own Jira account. Users sign in, save their Jira credentials, and connect a client through a tenant MCP endpoint. It also adds subscription billing and integrations such as Slack and Google Docs.

## Existing Features

- Remote MCP endpoints `/mcp` (streamable HTTP) and `/sse` on Cloudflare Workers, with GitHub and Google OAuth sign-in, linked accounts, and signed HTTP-only session cookies.
- Jira MCP tools (13): `createTask`, `searchJiraIssues`, `getProjects`, `getJiraProject`, `getJiraUsers`, `createJiraProject`, `createJiraIssueType`, `editJiraIssueType`, `deleteJiraIssueType`, `listJiraIssueTypes`, `getJiraProjectIssueTypes`, `createJiraSprint`, and `startJiraSprint`.
- Per-user Jira settings (base URL, email, API token) with a connection test endpoint and tenant-scoped internal access.
- Tenant MCP secret shown in Settings with generate and rotate controls, plus per-OS setup snippets for Cursor and `mcp-remote` clients.
- Persistent MCP sessions: a Node MCP service stores transport session data through the Go backend and PostgreSQL, so HTTP sessions survive service restarts.
- Go backend with PostgreSQL migrations, GitHub and Google auth, connected accounts, account deletion, Jira settings, integration tokens, API request metrics, and a background job queue.
- Billing: Stripe card checkout form, create and cancel subscription endpoints, Stripe Checkout session and webhook support, membership plans, and payment history APIs.
- React and Vite SPA with dashboard, Settings, Integrations, Billing, Pricing ($29/month), Terms, and Privacy pages.
- Integration framework with feature flags; Google Docs and Slack integration modules exist for connection, token storage, and client access.
- Automated tests with Vitest for tools, OAuth handlers, the MCP worker, session store, and dependency checks; Jenkins pipeline for build and deploy.

## Next Steps

1. **Complete Slack and Google Docs tools.** Slack has no connect flow in the UI yet, and Google Docs is limited to connection and token storage. Add OAuth connect for Slack and MCP tools to list channels, send messages, read and edit Google Docs, and search documents.
2. **Add `/jira` Slack commands.** Let teams bind a Slack channel to a Jira project and run `/jira project set`, `/jira create`, and `/jira search` from chat. Verify Slack signatures and respond within three seconds with async follow-ups.
3. **Expand the Jira toolset.** Add tools to edit, transition, assign, and comment on issues, log work, attach files, manage backlogs and boards, and update or complete sprints. The Jira client already has comment, dashboard, and sprint modules to build on.
4. **Enforce plans and usage limits.** Gate MCP access by active subscription, define limits per plan, and add upgrade or downgrade flows and invoices. Billing exists, but plan checks and self-serve plan changes are thin.
5. **Add a usage and health dashboard.** Show request counts, error rates, response times, and tool usage per tenant. The metrics API and request tracking exist, but the UI does not show them.
6. **Improve onboarding and client setup.** Add a live MCP connection test, one-click config download for Cursor, Claude Desktop, and Windsurf, and sample prompts so new users get a first successful tool call in minutes.
7. **Add team workspaces and audit logs.** Let users share a Jira tenant with teammates, assign roles, and review a log of tool calls and destructive actions with confirmation for risky operations.
8. **Add more integrations and automations.** Use the integration registry and job queue to add Discord, GitHub, or Notion, and scheduled or event-driven jobs such as daily sprint summaries or stale-issue reports.
