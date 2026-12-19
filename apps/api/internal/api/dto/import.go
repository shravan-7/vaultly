package dto

// ImportRequest is a file to import into a vault (Slice 9.1): its text,
// read in the browser, and how to read it. The same body previews and
// imports; nothing is kept between the two.
type ImportRequest struct {
	Format  string `json:"format" validate:"required,oneof=env bitwarden 1password csv"`
	Content string `json:"content"`
	// EnvMode for env: file (one environment-file secret, the default) or
	// variables (an API key per variable).
	EnvMode string `json:"envMode" validate:"omitempty,oneof=file variables"`
	// Label for env as a file.
	Label string `json:"label" validate:"max=128"`
	// Mapping for csv; without it, a preview returns only the headers.
	Mapping *ImportMapping `json:"mapping"`
}

// ImportMapping says which CSV column feeds what.
type ImportMapping struct {
	Type        string            `json:"type"`
	Label       string            `json:"label"`
	Fields      map[string]string `json:"fields"`
	Description string            `json:"description"`
	Tags        string            `json:"tags"`
	// Rest makes every other column a custom field.
	Rest bool `json:"rest"`
}

// ImportPlanResponse is what an import would do, or did: names, never
// values.
type ImportPlanResponse struct {
	// Headers are a CSV's columns, for its mapping; null for other formats.
	Headers  []string                `json:"headers"`
	Planned  []ImportPlannedResponse `json:"planned"`
	Problems []ImportProblemResponse `json:"problems"`
	// Created is how many secrets the import created; null on a preview.
	Created *int `json:"created"`
}

// ImportPlannedResponse is one secret to create.
type ImportPlannedResponse struct {
	Row          int      `json:"row"`
	Label        string   `json:"label"`
	Type         string   `json:"type"`
	Fields       []string `json:"fields"`
	CustomFields []string `json:"customFields"`
	Tags         []string `json:"tags"`
}

// ImportProblemResponse is a row that won't be imported, and why.
type ImportProblemResponse struct {
	Row    int    `json:"row"`
	Label  string `json:"label"`
	Reason string `json:"reason"`
}
