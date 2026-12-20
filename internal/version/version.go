// Package version holds the app version. Its colour follows from it, so a new release changes both.
package version

// Number is shown on the page and saved with every post.
const Number = "v0.1"

// Color is the Bulma colour of the navbar and the version tag.
var Color = ColorOf(Number)

// ColorOf maps a version to a Bulma colour name, also for posts saved by other versions.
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
