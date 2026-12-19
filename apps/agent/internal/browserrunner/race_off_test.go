//go:build !race

package browserrunner

// raceBuild is true when the tests run under the race detector, which slows
// every page call enough that elapsed time no longer measures the Runner.
const raceBuild = false
