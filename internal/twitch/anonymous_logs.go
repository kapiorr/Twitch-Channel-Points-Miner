package twitch

// withoutAddress takes the address out of a failed request's error while logs
// are anonymised: it can hold a streamer's login or channel id.
func (t *Client) withoutAddress(err error) error {
	if t.anonymizer.Enabled() {
		return causeWithoutURL(err)
	}
	return err
}

// forChannel says which channel a debug line is about, or nothing while logs
// are anonymised.
func (t *Client) forChannel(channelID string) string {
	if t.anonymizer.Enabled() {
		return ""
	}
	return " for channel " + channelID
}
