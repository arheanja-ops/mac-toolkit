package chat

import "errors"

// Plan is an action computed by the code from real data, shown to the user and
// executed only after an explicit "si". The model never writes its text.
type Plan struct {
	Tool  string   // action name
	Lines []string // what will happen, rendered by the code
	Risk  string   // "warn" (deletes) | "info"
	exec  func() (string, error)
}

// Execute runs the plan exactly as it was shown. Only Session calls it, after
// core.IsAffirmative accepted the user's answer.
func (p *Plan) Execute() (string, error) {
	if p == nil || p.exec == nil {
		return "", errors.New("no hay un plan que ejecutar")
	}
	return p.exec()
}

// NoPlan is returned by an action that has nothing to do (for example, no safe
// items to clean). It is a normal answer for the model, not a failure.
type NoPlan struct{ Msg string }

func (n NoPlan) Error() string { return n.Msg }
