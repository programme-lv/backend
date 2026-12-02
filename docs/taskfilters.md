# Task list origin filters

`GET /task-filters` returns the catalog of origin combinations that have tasks: olympiad → year → stage → division, with counts.

It is a separate path from `GET /tasks` on purpose:

- The list contains all task previews (names, images, origin and additional appearances).
- The tree includes the original source and every additional contest appearance.
- Chi would treat `GET /tasks/filters` as `{taskId}=filters`.

Empty/`NULL` `origin_olympiad` becomes the UI bucket `"other"`. That id is not stored in the column.

`origin_year` is normalized like LIO edition year: `"2024/2025"` → `"2025"`. `GET /tasks` previews use the same olympiad and year ids (`origin_olympiad`, `origin_year`). `olymp_stage` is stored as-is. `origin_divisions` stays the stored array; `"both"` exists only in this tree (and when the website matches `["junior","senior"]`).

Each task is counted once in each matching node, even if it appears in several
contests. A task with original LIO 2020 national origin and a LIO 2027 school
appearance belongs to both year/stage selections. The original fields remain
unchanged. The optional `appearances` array on previews and task detail contains
only additional contest occurrences, each with `olympiad`, `year`, `stage`, and
`divisions`. All filter criteria must match a single occurrence.

The additive `sources` catalog uses `{id, kind, count, years}`. A task's
`source_id` is its nonblank original olympiad first, otherwise `PPS` if its
organization is PPS (case-insensitive, trimmed), otherwise `other`. The same
rule is used in previews, task detail and source counts, so an LIO task with a
PPS organization remains LIO. Kinds are `olympiad`, `institution` and `other`;
PPS and other have empty years. Reused tasks can count under multiple sources, while the
legacy `olympiads` catalog still groups all blank olympiads under `other`,
including their year hierarchy. Existing origin fields retain their prior
meaning and normalization. LIO is first, other last, and remaining IDs sort
lexically.

Task edits invalidate list, detail and filter caches. Other changes outside the
edit endpoint can take up to the existing 20-second cache TTL to appear.

Appearances are managed through the admin-only `GET` and `PATCH
/tasks/{taskId}/appearances` endpoints. Both return `{appearances, revision}`;
PATCH replaces the complete additional-appearance list with the supplied
revision, and rejects stale updates. Only the task revision changes; tests and
submissions are unaffected. TaskZip updates preserve this metadata, but TaskZip
v1 exports do not include it.
