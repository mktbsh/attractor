// Package roleprotocol validates staged, least-authority role briefs and
// declarations. It has no I/O. Labels, reads and usage are self-reported:
// matching them cannot establish actor identity, isolation or actual cost.
package roleprotocol

type Role string

type Budget struct {
	Calls   int   `json:"calls"`
	Tokens  int64 `json:"tokens"`
	Seconds int   `json:"seconds"`
}

type Usage struct {
	Calls   *int   `json:"calls"`
	Tokens  *int64 `json:"tokens"`
	Seconds *int   `json:"seconds"`
}

type Assignment struct {
	Role      Role   `json:"role"`
	Principal string `json:"principal"`
	Context   string `json:"context"`
	Budget    Budget `json:"budget"`
}

type Plan struct {
	Schema      int          `json:"schema"`
	Task        string       `json:"task"`
	Scope       string       `json:"scope"`
	Base        string       `json:"base"`
	Experiment  string       `json:"experiment"`
	Knowledge   []string     `json:"knowledge"`
	Assignments []Assignment `json:"assignments"`
}

type View struct {
	Plan         string     `json:"plan"`
	Previous     string     `json:"previous"`
	Stage        int        `json:"stage"`
	Assignment   Assignment `json:"assignment"`
	Allowed      []string   `json:"allowed"`
	Capabilities []string   `json:"capabilities"`
	Forbidden    []string   `json:"forbidden"`
	Separation   string     `json:"separation"`
}

type Submission struct {
	View      string   `json:"view"`
	Role      Role     `json:"role"`
	Principal string   `json:"principal"`
	Context   string   `json:"context"`
	Reads     []string `json:"reads"`
	State     string   `json:"state"`
	Kind      string   `json:"kind"`
	Statement string   `json:"statement"`
	Commit    string   `json:"commit"`
	Evidence  string   `json:"evidence"`
	Judgment  string   `json:"judgment"`
	Falsifier string   `json:"falsifier"`
	Horizon   string   `json:"horizon"`
	Usage     Usage    `json:"usage"`
}

type Assessment struct {
	Role   Role   `json:"role"`
	State  string `json:"state"`
	Budget string `json:"budget"`
	Reason string `json:"reason"`
}
