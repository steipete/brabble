package silence

import "time"

// Reference is the clock the silence watchdog compares with now.
// No transcript yet means the daemon start, not the Unix epoch.
func Reference(startedAt time.Time, lastHeardNano int64) time.Time {
	if lastHeardNano == 0 {
		return startedAt
	}
	return time.Unix(0, lastHeardNano)
}
