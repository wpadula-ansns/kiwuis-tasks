// Package version holds the app version. Its colour follows from it, so a new release changes both.
package version

// Number is shown on the page and sent with every post, so the classroom server shows who has updated.
const Number = "v0.1"

// Color is the Bulma colour of the navbar and the version tag.
var Color = ColorOf(Number)

// ColorOf maps a version to a Bulma colour name; the classroom server uses it for posts from every version.
func ColorOf(v string) string {
	switch v {
	case "v0.1":
		return "link"
	case "v0.2":
		return "success"
	default:
		return "dark"
	}
}
