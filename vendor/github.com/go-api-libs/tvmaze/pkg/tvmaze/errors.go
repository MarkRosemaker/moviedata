// Package tvmaze is a client for the TVmaze API, which offers shows, episodes, cast and schedules of television.
package tvmaze

import "fmt"

// Error says what the API refused, and why where the API does.
func (e Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("%s (%d)", e.Name, e.Status)
	}

	return fmt.Sprintf("%s (%d): %s", e.Name, e.Status, e.Message)
}
