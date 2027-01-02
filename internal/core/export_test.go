package core

// PlanHostForTest exposes planHost to the external tests.
func (c *Core) PlanHostForTest(hostID string) bool { return c.planHost(hostID) }

// FetchFailureForTest exposes fetchFailure.
func FetchFailureForTest(log string) string { return fetchFailure(log) }

// BusyForTest: a job of an SSH or demo host is still at work. It ends in the database first; what
// follows from it (the inventory, a restart) comes after that.
func (c *Core) BusyForTest() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.localBusy) > 0
}

// UpdateStateForTest exposes updateState.
func (c *Core) UpdateStateForTest(hostID string, f func(*HostState)) { c.updateState(hostID, f) }

// QueueRebootForTest exposes queueReboot for a policy restart.
func (c *Core) QueueRebootForTest(hostID, trigger string, until int64) (string, error) {
	h, err := c.Host(hostID)
	if err != nil {
		return "", err
	}
	return c.queueReboot(h, c.policyOf(h), trigger, until, false)
}
