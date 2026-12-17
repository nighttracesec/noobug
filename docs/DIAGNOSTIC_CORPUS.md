# Diagnostic corpus

The automated corpus uses synthetic, local fixtures. It runs each ordinary fixture once without NOOBUG and once through `CaptureCommand`, compares child exit/output behavior, then checks the stored record. The corpus validates outcome capture and pass-through behavior; it is not a user study and does not prove faster diagnosis or root-cause detection.

| Scenario | Controlled fixture | What NOOBUG records | What it does not identify |
|---|---|---|---|
| Missing file | Opens a deliberately absent local path | Failure status, exit code, duration, executable basename, platform, workspace identity | The path or failed file operation |
| Missing dependency | Checks for a deliberately absent fixture dependency | Failure status and exit code | Dependency resolution or package graph |
| Incompatible dependency | Reads a local fixture version that does not meet the required version | Failure status and exit code | The file or version comparison that caused the failure |
| Required environment variable absent | Checks an intentionally empty fixture variable | Failure status and exit code | The variable name or value; environment is not persisted |
| Child process fails | Child exits nonzero and parent returns its code | Parent outcome; child may appear in sampled process observations | Complete child event history or child-specific output as stored evidence |
| Parent fails after child succeeds | Successful child followed by a failing parent | Parent outcome and exit code | Which internal step caused the parent failure |
| Local service unavailable | Closes a loopback listener before a local connection attempt | Failure status and exit code | Socket, endpoint, or request details |
| Timeout | A local process sleeps beyond a 250 ms wrapper timeout | `interrupted` status, timeout error code, no guessed child exit code | Internal state at the time of interruption |
| Permission error | Reads a fixture file denied to the current user | Failure status and exit code | The denied path or access-control decision |
| Incompatible runtime | Compares the current Go test runtime to a deliberately mismatched fixture requirement | Failure status and exit code | General runtime/dependency inventory |
| Successful execution | Prints one fixed line and exits zero | Success status and zero exit code | Application inputs or internal state |
| Missing executable | Attempts to start a nonexistent executable | `spawn_failed` status and generic start-failure code | Full search-path resolution details |

The tests assert that stdout and stderr remain available to the caller and are not inserted into the database. Failure records primarily add status, exit code, timing, platform, and limited process/workspace metadata. Most fixture causes therefore remain distinguishable only from the command's normal output, which the user must inspect separately.

This is a reproducibility corpus for the present implementation, not evidence of diagnostic effectiveness. See [measured results and limits](DIAGNOSTIC_RESULTS.md).
