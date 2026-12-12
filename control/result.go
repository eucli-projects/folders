package control

// Reply is stable across success and failure. Version is an opaque content token.
type Reply struct {
	OK        bool   `json:"ok"`
	Operation string `json:"operation"`
	Category  string `json:"category,omitempty"`
	ID        string `json:"id,omitempty"`
	Version   string `json:"version,omitempty"`
	Data      any    `json:"data,omitempty"`
	Error     string `json:"error,omitempty"`
}
