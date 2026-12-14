package service

import "strings"

// The site label identifies our application build, not an upstream runtime tag.
// Other suffixes (including prereleases and development versions) stay intact.
func credentialWorkerReleaseVersion(version string) string {
	return strings.TrimSuffix(version, "-qiandai")
}
