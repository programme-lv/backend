# Classes

`modules/class` lets a teacher group pupils, assign tasks and see results.
Pupils use their own accounts and join with a code.

## Access

- `users.is_teacher` marks teacher accounts. Only admin sets it (`POST /teachers`).
  It is read from the database on every request, not from the session token.
- Every teacher query also requires the flag. Withdrawing it closes the classes
  immediately; restoring it brings them back.
- A class that exists but is not yours is reported as `404 class_not_found`.
- Being in a class gives its teacher the pupil's name, results and code for the
  assigned tasks only. The website tells pupils this before they join, so do not
  widen it without changing that text.
- Code access is `class.TeachesAuthor`, passed to the submission service with
  `srvc.WithCodeAccess`. It ends when the pupil leaves or the task is unassigned.

## Endpoints

| Endpoint | Who |
| --- | --- |
| `GET /classes`, `POST /classes` | teacher |
| `GET`, `PATCH`, `DELETE /classes/{id}` | the class teacher |
| `POST /classes/{id}/tasks`, `DELETE /classes/{id}/tasks/{task}` | the class teacher |
| `DELETE /classes/{id}/members/{uuid}` | the class teacher |
| `DELETE /classes/{id}/members/me` | the pupil |
| `GET /class-invites/{code}` | anyone with the code |
| `POST /class-invites/{code}/join` | signed in |
| `GET /assignments` | signed in, own classes only |
| `GET /teachers`, `POST /teachers` | admin |

`POST /classes/{id}/tasks` takes `task_ids` and `due_on` (`YYYY-MM-DD` or empty).
Assigning a task again only moves its due date. One missing task rejects the
whole request.

Class lists and details include `task_ids`, so that the task page can tell which
classes already have the task.

## Results

The best finished submission counts: most points, then the earliest. Results
from before the class or the assignment count too. `late` means that this
submission was sent after the due date, which is a calendar day in
`Europe/Riga`, inclusive.

Results are read straight from `submissions` and `evaluations`, one query per
page, so there is nothing to keep in sync.

Do not pair names from `TaskService.ResolveNames` with the IDs you passed in: it
returns them sorted by ID. The class queries read task names themselves.

## Verification

```bash
go test -tags=integration ./modules/class/...
go test ./modules/subm/srvc/
```
