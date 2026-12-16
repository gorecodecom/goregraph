package engine

func RefreshWatcher(dirty bool) bool {
	if !dirty {
		return false
	}
	return true
}

func RetryDelay(attempts int) int { return min(attempts*2, 30) }
