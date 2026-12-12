# 0005. Refresh an open board at an interval set in code

- Status: Accepted
- Date: 2026-12-12

Amends [0003](0003-query-jira-live-without-local-storage.md), which fixed the polling interval at 30 to 60 seconds.

## Context

[0003](0003-query-jira-live-without-local-storage.md) keeps an open board current by polling Jira every 30 to 60 seconds while the browser tab is visible, with a button to refresh now.
In use, that turned out more often than a board needs: its cards move a few times an hour, and a refresh re-renders the whole board under the reader.
The right interval is a matter of feel that may change again, and a record is the wrong place to tune it.

## Decision

- Refresh an open board at an interval set in the code, while its browser tab is visible, and keep the button to refresh now.
  Change the interval in the code without a new record.
- Do not refresh when the tab comes back into view: a tab that was hidden catches up at its next scheduled refresh.
- Show how long ago the board was loaded, so the reader can tell when to refresh by hand.

The rest of [0003](0003-query-jira-live-without-local-storage.md) stands.

## Alternatives considered

- **A fixed interval in this record, as 0003 had**: every tweak to it would need another record.
- **Refresh whenever the tab comes back into view**: a returning reader always sees current cards, but switching tabs briefly costs a load each time.

## Consequences

- A card moved in Jira can take up to one interval to move on an open board, or longer after its tab was hidden; the button and the time since the last load make that visible.
