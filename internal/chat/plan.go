package chat

// Plan is an action computed by the code from real data, shown to the user and
// executed only after an explicit "si". Filled in by the action tools.
type Plan struct {
	Tool  string   // action name
	Lines []string // what will happen, rendered by the code (never by the model)
	Risk  string   // "safe" | "warn"
	exec  func() (string, error)
}
