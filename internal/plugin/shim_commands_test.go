package plugin

import (
	"slices"
	"testing"
)

// npm/npx need a dispatcher but must stay out of the version probes: `npm -v`
// reports the package manager version, not the Node.js version.
func TestNodeShimCommandsCoverPackageManagers(t *testing.T) {
	for _, want := range []string{"node", "npm", "npx"} {
		if !slices.Contains(ShimCommands("node"), want) {
			t.Fatalf("shim commands miss %s: %v", want, ShimCommands("node"))
		}
	}
	for _, unwanted := range []string{"npm", "npx"} {
		if slices.Contains(DetectCommands()["node"], unwanted) {
			t.Fatalf("%s must not probe the node version", unwanted)
		}
	}
}
