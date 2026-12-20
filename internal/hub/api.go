// Package hub is the classroom server: it collects posts and chat messages from the students' apps
// and shows them on a read-only page for the projector. It runs only during the classes,
// so the students' apps must work without it.
package hub

import "time"

// Post is a post in the API. The image is sent as a multipart file and served at /zdjecie/{uid}.
type Post struct {
	UID     string    `json:"uid"`
	Nick    string    `json:"nick"`
	Body    string    `json:"body"`
	Pod     string    `json:"pod"`
	Version string    `json:"version"`
	Created time.Time `json:"created"`
	Image   bool      `json:"image"`
}

// Message is a chat message in the API.
type Message struct {
	UID     string    `json:"uid"`
	Nick    string    `json:"nick"`
	Body    string    `json:"body"`
	Pod     string    `json:"pod"`
	Version string    `json:"version"`
	Created time.Time `json:"created"`
}
