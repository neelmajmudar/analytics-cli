# LinkedIn Analytics API — Parameter Matrix

Reference for the **35 LinkedIn-only** endpoints wrapped by `analytics-cli`. Drives the
correctness of `openapi.yaml`. Source-of-truth: route handlers under
`linkedin-analysis/src/app/api/**/route.ts`.

> The four X-only / 501-for-LinkedIn endpoints are **excluded**:
> `engagement-analysis`, `engagement-over-time`, `content-format-performance`,
> `trending-content`.

---

## 1. Auth contract

Every route calls `requireAuth(request)` from `src/lib/http/auth.ts`. Auth is one of:

- `Authorization: Bearer <API_SECRET_TOKEN>`
- `X-API-Key: <API_SECRET_TOKEN>`

Server requires the `API_SECRET_TOKEN` env var to be set; missing token → 500.
Missing/invalid header → 401/403. The OpenAPI spec models this as a single
`bearerAuth` HTTP-Bearer security scheme (the `X-API-Key` alternative exists at
runtime but is redundant for the CLI — Bearer is the canonical form).

## 2. Platform handling — `analytics-cli` never sends `platform`

`parsePlatform` (`src/schemas/query.schema.ts:20`) defaults to `'linkedin'` when the
param is missing. Every endpoint short-circuits to `501` when `platform=x` on
endpoints that don't support X. The CLI is LinkedIn-only, so we **never emit a
`platform` query param** and the OpenAPI spec deliberately omits it.

## 3. Shared helper semantics (`src/services/analytics/_query.ts`)

- `resolveCompanyIds(companyIds, companyId)` — multi-value `companyIds` **wins**
  over the singleton `companyId`. Empty `companyIds` falls back to `companyId`.
- `resolvePersonIds(personIds, personId)` — same precedence; `personIds` wins.
- `parseIdList(raw)` — comma-separated; empty segments dropped; `undefined` if
  no IDs remain.
- Routes that take both `includeReposts` and `onlyReposts` apply
  `if (onlyReposts) filters.onlyReposts = true; else if (!includeReposts) filters.includeReposts = false;`
  — so **`onlyReposts=true` wins** over `includeReposts=false`.
- `source` (`company` | `people`) is **ignored when `personIds` is present**
  (every analytics route guards `if (!personIds && (source === ...))`).
- `includeReposts` defaults to `true` (only `includeReposts=false` toggles it off).
- `onlyReposts` defaults to `false`.

## 4. Canonical enums

- **LinkedIn post categories** (`src/domain/post.types.ts:10-20`,
  also documented in `src/lib/classification/prompts.ts`):
  `hiring`, `personal_story`, `company_update`, `customer_highlight`,
  `product_update`, `industry_insight`, `celebratory`, `event`, `meme`.
- **LinkedIn media types** (`src/domain/post.types.ts:5-7`):
  `text_only`, `image`, `video`, `carousel`, `document`, `poll`, `other`.
- **Aggregation buckets** (`TimeBucket`): `daily`, `weekly`, `monthly`, `quarterly`.
- **Source**: `company`, `people`.

---

## 5. Resource endpoints (6)

### `GET /api/companies`
- Honored: *(none beyond auth — `platform` defaults to linkedin and is omitted)*.
- Returns: array of companies enriched with `post_count`, `repost_count`,
  `last_scraped_at`.

### `GET /api/companies/{id}`
- Path: `id` (uuid). No query params honored.

### `GET /api/people`
- Query: `companyId` (optional). Filters people to that company.

### `GET /api/people/{id}`
- Path: `id`. No query params honored.

### `GET /api/posts`
- Filters: `companyId`, `companyIds`, `personId`, `personIds`, `category`,
  `mediaType`, `dayOfWeek` (0-6; DOW filter requires post-fetch JS filtering),
  `timezone` (default `UTC`, only used when `dayOfWeek` is present),
  `isClassified` (boolean), `dateFrom`, `dateTo` (ISO date), `source`,
  `includeReposts`, `onlyReposts`, `includeReshares` (forced `true` when
  `onlyReposts=true`).
- Pagination: `limit` (1–1000, default 100), `offset` (default 0).
- Sort: `sortBy` ∈ {`post_date`, `like_count`, `comment_count`, `share_count`}
  (default `post_date`); `sortDir` ∈ {`asc`, `desc`} (default `desc`).
- Quirks: `companyIds` wins over `companyId`; `personIds` wins over `personId`;
  `personIds` overrides `source`; `includeReshares` auto-on when
  `onlyReposts=true`.

### `GET /api/posts/{id}`
- Path: `id`. No query params honored.

---

## 6. Analytics core (8)

### `GET /api/analytics/summary-stats`
- Honored: `companyIds`, `companyId`, `personIds`, `source`, `includeReposts`,
  `onlyReposts`.
- Quirk: uses `resolvePersonIds(personIds, null)` — `personId` is **not** honored.

### `GET /api/analytics/cadence-hourly`
- Honored: `companyIds`, `companyId`, `personIds`, `personId`, `source`,
  `timezone` (default `UTC`), `includeReposts`, `onlyReposts`.

### `GET /api/analytics/cadence-day-of-week`
- Same params as cadence-hourly (also honors `timezone`, default `UTC`).

### `GET /api/analytics/cadence-monthly`
- Honored: `companyId` (singular only — `companyIds` is **silently ignored**),
  `personIds`, `personId`, `source`, `includeReposts`.
- Quirk: does **not** honor `onlyReposts` (silently ignored).

### `GET /api/analytics/category-breakdown`
- Honored: `companyIds`, `companyId`, `personIds`, `personId`, `source`,
  `dateFrom`, `dateTo`, `includeReposts`, `onlyReposts`.

### `GET /api/analytics/category-over-time`
- Honored: `companyIds`, `companyId`, `personIds`, `personId`, `source`,
  `aggregation` (default `daily`), `includeReposts`, `onlyReposts`.

### `GET /api/analytics/category-performance`
- Honored: `companyIds`, `companyId`, `personIds`, `personId`, `source`,
  `includeReposts`, `onlyReposts`.
- Response is the **typed** `CategoryPerformanceResult` shape, encoded in OpenAPI:
  `{ categories: [{ category, label, color, avgLikes, medianLikes, avgComments,
  avgShares, avgEngagement, totalPosts, avgLikesPerFollower, robustAvgLikes,
  robustAvgEngagement, medianEngagement }] }`. Source:
  `src/services/analytics/categories.service.ts:48-66`.

### `GET /api/analytics/company-trends`
- Honored: `companyIds`, `personIds`, `dateFrom`, `dateTo`,
  `aggregation` (default `monthly`), `source` (default `'company'` —
  unique to this route), `includeReposts`.
- Quirks: uses `resolveCompanyIds(companyIds, null)` and
  `resolvePersonIds(personIds, null)` — singular `companyId`/`personId` are
  **not** honored. `onlyReposts` is **not** honored.

---

## 7. Analytics media (2)

### `GET /api/analytics/media-type-performance`
- Honored: `companyIds`, `companyId`, `personIds`, `personId`, `source`,
  `granular` (boolean, default `false`), `includeReposts`, `onlyReposts`.

### `GET /api/analytics/media-type-over-time`
- Honored: `companyIds`, `companyId`, `personIds`, `personId`, `source`,
  `aggregation` (default `daily`), `includeReposts`, `onlyReposts`.

---

## 8. Analytics team/post (3)

### `GET /api/analytics/team-performance`
- Honored: `companyId`, `personIds`, `dateFrom`, `dateTo`,
  `aggregation` (default `monthly`), `includeReposts`, `onlyReposts`.
- **Required**: at least one of `companyId` or `personIds` — otherwise 400.
- Quirks: uses `resolvePersonIds(personIds, null)` — `personId` not honored.
  Uses singular `companyId` only — `companyIds` **not** honored.

### `GET /api/analytics/team-coordination`
- Honored: `companyId`, `includeReposts`, `onlyReposts`.
- **Required**: `companyId` — otherwise 400.

### `GET /api/analytics/post-performance`
- Honored: `personId`, `dateFrom`, `dateTo`, `includeReposts`.
- **Required**: `personId` — otherwise 400.
- Quirk: `onlyReposts` is **not** honored.

---

## 9. Analytics person (7) — uniform contract

All seven endpoints share the same param set:

- **Required**: `primaryPersonId`, `peerPersonIds` (comma-separated; ≥1 ID).
  Missing → 400.
- Optional: `includeReposts` (default `true`), `onlyReposts` (default `false`).

Endpoints:

| Endpoint                                       | Extra params                                  |
| ---------------------------------------------- | --------------------------------------------- |
| `GET /api/analytics/person-analysis`           | —                                             |
| `GET /api/analytics/person-benchmark`          | —                                             |
| `GET /api/analytics/person-cadence`            | —                                             |
| `GET /api/analytics/person-content-mix`        | —                                             |
| `GET /api/analytics/person-media-effectiveness`| —                                             |
| `GET /api/analytics/person-top-posts`          | `limit` (default 20, capped at 100)           |
| `GET /api/analytics/person-trends`             | —                                             |

These routes do **not** call `parsePlatform`. They have no `platform=x` guard
(they're inherently LinkedIn-only by virtue of the `people` table).

---

## 10. Analytics competitive (6) — uniform contract

All six share:

- **Required**: `primaryCompanyId`, `competitorIds` (comma-separated). Missing → 400.
- Optional: `includeReposts` (default `true`), `onlyReposts` (default `false`).

Endpoints:

| Endpoint                                              | Extra params                                                                    |
| ----------------------------------------------------- | ------------------------------------------------------------------------------- |
| `GET /api/analytics/competitive/best-time-to-post`    | —                                                                               |
| `GET /api/analytics/competitive/content-gaps`         | —                                                                               |
| `GET /api/analytics/competitive/engagement-rates`     | —                                                                               |
| `GET /api/analytics/competitive/frequency-velocity`   | —                                                                               |
| `GET /api/analytics/competitive/share-of-voice`       | —                                                                               |
| `GET /api/analytics/competitive/team-coordination-boost` | `teamMemberOverrides` — JSON-encoded `Record<string, string[]>` (companyId → personIds[]). Invalid JSON → 400. |

---

## 11. Defaults summary

| Param            | Default                                                                |
| ---------------- | ---------------------------------------------------------------------- |
| `includeReposts` | `true`                                                                 |
| `onlyReposts`    | `false`                                                                |
| `timezone`       | `UTC` (cadence-hourly, cadence-day-of-week, posts when dayOfWeek used) |
| `aggregation`    | `daily` (category-over-time, media-type-over-time); `monthly` (company-trends, team-performance) |
| `source` (company-trends only) | `company` (others: unset)                                |
| `granular`       | `false` (media-type-performance only)                                  |
| `limit`          | 100 (posts; max 1000); 20 (person-top-posts; max 100)                  |
| `offset`         | 0                                                                      |
| `sortBy`         | `post_date` (posts)                                                    |
| `sortDir`        | `desc` (posts)                                                         |
