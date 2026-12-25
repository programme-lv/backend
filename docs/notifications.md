# Notifications

`modules/notification` stores the messages a user sees behind the bell on the
website. They are never sent by email. Phone alerts for the administrators are
a separate feature: [submission activity](submission-notifications.md).

## Score changed

The only kind so far is `score_changed`: a rejudge gave a submission a different
score. The submission service calls `NotifyIfScoreChanged` after it stores each
finished evaluation (`srvc.WithEvalFinished`), so every rejudge is covered and
nobody has to send anything by hand.

- The first evaluation of a submission is not news.
- Evaluations that failed because of the judge are ignored on both sides. A
  tester outage is not a score of zero.
- A submission has at most one unread notification. A later rejudge replaces it
  but keeps the old score, which is the one the author last knew. If the score
  returns to that, the notification disappears.
- A failure to notify is logged and does not affect the evaluation.

A row refers to the two evaluations and does not copy their scores.

## Endpoints

Both need a signed-in user and only touch that user's rows.

| Endpoint | Result |
| --- | --- |
| `GET /notifications` | unread ones and those read in the last 30 days, newest first, at most 500; the website groups them by day |
| `POST /notifications/read` | marks everything up to `last_id` as read |

`last_id` is the newest notification the page has shown. One that arrives in the
meantime stays unread.

## Verification

```bash
go test -tags=integration ./modules/notification/...
go test ./modules/subm/srvc/
```
