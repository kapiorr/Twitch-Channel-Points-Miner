package notify

import "time"

// withoutWaits makes a delivery try again at once.
func withoutWaits(d *delivery) { d.sleep = func(time.Duration) {} }
