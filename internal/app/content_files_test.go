package app

import "testing"

func TestUsedMediaDirPath(t *testing.T) {
	const published, draft = "deploy/media/post/x", "drafts/media/post/x"
	for name, test := range map[string]struct {
		files    []string
		expected string
	}{
		"published":                        {[]string{published + "/1.jpg"}, published},
		"draft":                            {[]string{draft + "/1.jpg"}, draft},
		"both":                             {[]string{published + "/1.jpg", draft + "/1.jpg"}, published},
		"neither":                          {nil, published},
		"file in a sub-dir":                {[]string{draft + "/sub/1.jpg"}, draft},
		"nothing but thumbnails published": {[]string{published + "/1.jpg_480_thumb.jpg", draft + "/1.jpg"}, draft},
	} {
		t.Run(name, func(t *testing.T) {
			newTestSite(t, nil)
			createDir(published)
			for _, path := range test.files {
				writeTestFile(t, path, "")
			}
			if actual := usedMediaDirPath(contentRef{Post, "x"}); actual != test.expected {
				t.Errorf("expected %s, got %s", test.expected, actual)
			}
		})
	}
}
