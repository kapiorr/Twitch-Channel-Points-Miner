package prediction

// RefusedError is a bet that was certainly not placed: Twitch turned it down,
// or it was never sent. After any other error, such as a timeout, Twitch may
// have taken the bet all the same.
type RefusedError struct{ Err error }

func (e RefusedError) Error() string { return e.Err.Error() }
func (e RefusedError) Unwrap() error { return e.Err }
