package learning

type UnitCompletionStatus struct {
	Direct     bool
	Recognized bool
}

func (status UnitCompletionStatus) Completed() bool {
	return status.Direct || status.Recognized
}
