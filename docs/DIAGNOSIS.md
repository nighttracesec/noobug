# Diagnosing supplied evidence

`noobug diagnose [--db PATH] [--trace FILE] RUN_ID` prints a JSON report for an existing run. The optional trace file is read locally, with a 4 MiB limit. NOOBUG does not store the file or add it to exports. The report contains file paths and may require review before sharing.

The parser recognizes common printed Python, JavaScript and Go frames. It reports observed locations and selects a tentative candidate based on stack order. The candidate can be library code or a symptom. `cause_confirmed` remains false because a stack does not prove causation. Unsupported or missing traces produce no candidate.

```sh
noobug diagnose --trace failure.txt RUN_ID
```

By default capture passes stdout and stderr through without saving them. To retain stderr for a failure, opt in when starting the command:

```sh
noobug capture --stderr-file failure.txt -- COMMAND ARG
noobug runs
noobug diagnose --trace failure.txt RUN_ID
```

The file must not already exist. It may contain sensitive values or grow with command output. Review it before sharing. It is separate from the SQLite record and is not included in exports. An agent can use the repository skills under `.agents/skills` to interpret records and identify missing evidence. Skill discovery depends on the agent environment and the repository being available to it.

## Distributed events

`noobug trace --events events.jsonl RUN_ID` groups supplied spans by trace ID and sorts them by observed start time. Each line is a JSON object with `trace_id`, `span_id`, `service`, `start` and `end` in RFC 3339 format. `parent_span_id` and `status` are optional. For example

```json
{"trace_id":"test-1","span_id":"request","service":"api","start":"2026-01-01T00:00:00Z","end":"2026-01-01T00:00:02Z"}
{"trace_id":"test-1","span_id":"work","parent_span_id":"request","service":"worker","start":"2026-01-01T00:00:01Z","end":"2026-01-01T00:00:02Z"}
```

Supply events belonging to the run yourself. The run ID labels the report and does not verify the association. Duplicate span IDs and invalid intervals are rejected. Missing parents and cycles are reported. The reader accepts at most 10,000 lines, 1 MiB per line and 16 MiB in total. The command does not collect events automatically or persist them in the database or exports. Clock skew can affect the displayed order.

## Scope and limits

The parser does not instrument applications, collect distributed spans, prove a root cause, or replay execution. Current process sampling can miss short-lived events and cannot reconstruct thread schedules. Deterministic replay requires control of relevant inputs, scheduling and external responses. Distributed investigations also need application-provided correlation IDs and span relationships. These capabilities remain future work.

For a report, distinguish observed locations, hypotheses and causes confirmed by a controlled experiment. Preserve the run ID, the source of each observation and the outcome of any repeat attempt.
