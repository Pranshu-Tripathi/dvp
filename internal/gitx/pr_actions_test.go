package gitx

import "testing"

func TestUnresolvedPRThreadsAcrossPages(t *testing.T) {
	var d PRDetails
	err := d.readThreads([]byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[{"isResolved":true,"comments":{"nodes":[{"body":"fixed"}]}}]}}}}}
 {"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[{"isResolved":false,"path":"file.go","comments":{"nodes":[{"body":"please fix","author":{"login":"reader"}}]}}]}}}}}`))
	if err != nil || len(d.Feedback) != 1 || d.Feedback[0].Author != "reader" || d.Feedback[0].Body != "please fix" {
		t.Fatal(d, err)
	}
}
