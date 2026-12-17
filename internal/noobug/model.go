package noobug

import "time"

const SchemaVersion = 1

type ProcessObservation struct {
	PID        int       `json:"pid"`
	ParentPID  int       `json:"parent_pid"`
	StartedID  string    `json:"started_id"`
	Name       string    `json:"name"`
	ObservedAt time.Time `json:"observed_at"`
	Certainty  string    `json:"certainty"`
}

type Run struct {
	ID                  string               `json:"id"`
	SchemaVersion       int                  `json:"schema_version"`
	Status              string               `json:"status"`
	CreatedAt           time.Time            `json:"created_at"`
	StartedAt           time.Time            `json:"started_at"`
	EndedAt             *time.Time           `json:"ended_at,omitempty"`
	DurationMS          *int64               `json:"duration_ms,omitempty"`
	Platform            string               `json:"platform"`
	Architecture        string               `json:"architecture"`
	Executable          string               `json:"executable"`
	ArgumentCount       int                  `json:"argument_count"`
	PID                 *int                 `json:"pid,omitempty"`
	ProcessStartedID    string               `json:"process_started_id,omitempty"`
	SystemBootID        string               `json:"system_boot_id,omitempty"`
	ControllerPID       *int                 `json:"controller_pid,omitempty"`
	ControllerStartedID string               `json:"controller_started_id,omitempty"`
	ControllerBootID    string               `json:"controller_boot_id,omitempty"`
	ExitCode            *int                 `json:"exit_code,omitempty"`
	WorkspaceIdentity   string               `json:"workspace_identity_sha256"`
	RepositoryCommit    string               `json:"repository_commit,omitempty"`
	RepositoryDirty     *bool                `json:"repository_dirty,omitempty"`
	ProcessCoverage     string               `json:"process_coverage"`
	ProcessObservations []ProcessObservation `json:"process_observations,omitempty"`
	ResultCertainty     string               `json:"result_certainty"`
	ControllerMissing   bool                 `json:"controller_missing,omitempty"`
	RecoveryNote        string               `json:"recovery_note,omitempty"`
	ErrorCode           string               `json:"error_code,omitempty"`
}

type Relation struct {
	From       string    `json:"from"`
	To         string    `json:"to"`
	Type       string    `json:"type"`
	Certainty  string    `json:"certainty"`
	ObservedAt time.Time `json:"observed_at"`
}

type ExportPayload struct {
	FormatVersion int        `json:"format_version"`
	Run           Run        `json:"run"`
	Relations     []Relation `json:"relations"`
}

type ExportEnvelope struct {
	Payload       ExportPayload `json:"payload"`
	PayloadSHA256 string        `json:"payload_sha256"`
}
