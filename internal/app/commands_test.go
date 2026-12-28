package app

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCleanupWithoutGeneratedDirs(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nA"})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("cleanup must not require the dirs to exist: %v", r)
		}
	}()
	_cleanup(config, commandCleanupTargetContent)
}

func TestCleanupWithoutTarget(t *testing.T) {
	kept := []string{
		"deploy/index.html",
		"deploy/page/a.html",
		"deploy/post/a.html",
		"deploy/tags/taga/index.html",
		"deploy/archive/2026-01/index.html",
		"deploy/collections/games/one/index.html",
		"deploy/media/post/a/1.jpg",
		"deploy/media/post/gone/1.jpg",
	}
	removed := []string{
		"deploy/page/gone.html",
		"deploy/post/gone.html",
		"deploy/media/post/a/1.jpg_480_thumb.jpg",
		"deploy/search.html",
		"deploy/search.json",
	}
	files := map[string]string{
		"pages/a.md": "A",
		// a content mistake must not get in the way
		"posts/a.md": "---\ndate: 2026-13-45\ntags: TagA\n---\n\nA",
	}
	for _, path := range append(kept, removed...) {
		files[path] = "generated earlier"
	}
	config := newTestSite(t, files)
	config.useThumbs = false
	config.enableSearch = false

	_cleanup(config, commandCleanupOptionDryRun)
	requireFiles(t, append(kept, removed...), true)

	_cleanup(config)
	requireFiles(t, kept, true)
	requireFiles(t, removed, false)
}

func TestStatsWritesNothing(t *testing.T) {
	config := newTestSite(t, map[string]string{"posts/a.md": "---\ndate: 2026-01-01\n---\n\nA"})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("stats must not require the deploy dir to exist: %v", r)
		}
	}()

	_stats(config)
	createDir(deployDirName)
	_stats(config)

	if entries := readDirIfExists(deployDirName); len(entries) > 0 {
		t.Errorf("stats must not write any files, got %v", entries)
	}
}

func TestCleanupContentDeletesOldFileOfHomePage(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"pages/about.md": "Text",
		"pages/other.md": "Text",
		"posts/about.md": "---\ndate: 2026-01-01\n---\n\nText",
	})
	requireErrorsContaining(t, generateSite(config))
	files := []string{"deploy/page/about.html", "deploy/page/other.html", "deploy/post/about.html"}

	_cleanup(config, commandCleanupTargetContent)
	requireFiles(t, files, true)

	config.homePage = "about"
	_cleanup(config, commandCleanupTargetContent, commandCleanupOptionDryRun)
	requireFiles(t, files, true)

	_cleanup(config, commandCleanupTargetContent)
	requireFiles(t, files[:1], false)
	requireFiles(t, files[1:], true)
}

func TestCleanupContentDeletesFilesThatWereNotGenerated(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": "---\ndate: 2026-01-01\ntags:\n  - x\ncollections:\n  Games:\n    - One\n---\n\nText",
		"posts/b.md": "---\ndate: 2026-02-01\ntags:\n  - only-b\n---\n\nText",
		"pages/p.md": "Text",
	})
	requireErrorsContaining(t, generateSite(config))
	generated := []string{
		"deploy/index.html", "deploy/posts/index.html", "deploy/archive/index.html", "deploy/archive/2026-01/index.html",
		"deploy/tags/index.html", "deploy/tags/x/index.html", "deploy/collections/games/index.html", "deploy/collections/games/one/index.html",
	}
	kept := []string{
		// the root is also the place for the user's own files
		"deploy/index (conflicted).html",
		"deploy/archive/notes.txt",
		"deploy/res/own.html",
	}
	copies := []string{
		"deploy/posts/index (conflicted).html",
		"deploy/archive/index-copy.html",
		"deploy/archive/2026-01/2 (1).html",
		"deploy/archive/2026-02/index (conflicted).html",
		"deploy/tags/only-b/index (conflicted).html",
		"deploy/collections/games/one/index~.html",
	}
	for _, path := range append(slices.Clone(kept), copies...) {
		writeTestFile(t, path, "copy")
	}
	deleteFile("posts/b.md")
	requireErrorsContaining(t, generateSite(config))
	requireFiles(t, slices.Concat(generated, kept, copies), true)

	_cleanup(config, commandCleanupTargetContent, commandCleanupOptionDryRun)
	requireFiles(t, slices.Concat(generated, kept, copies), true)

	_cleanup(config, commandCleanupTargetContent)
	requireFiles(t, slices.Concat(generated, kept), true)
	requireFiles(t, copies, false)
	for _, dir := range []string{"deploy/archive/2026-02", "deploy/tags/only-b"} {
		if dirExists(dir) {
			t.Errorf("%s: an empty dir must not be left behind", dir)
		}
	}
}

func draftPath(path string) string {
	if isDraftable := strings.HasPrefix(path, "posts/") || strings.HasPrefix(path, "pages/"); isDraftable {
		return "drafts/" + path
	}
	return strings.Replace(path, "deploy/media/", "drafts/media/", 1)
}

func withoutDraftsDir(path string) string {
	return strings.TrimPrefix(strings.Replace(path, "drafts/media/", "deploy/media/", 1), "drafts/")
}

func TestInspectTreatsDraftsLikePosts(t *testing.T) {
	const image = "image"
	for name, files := range map[string]map[string]string{
		"nothing wrong":        {"posts/x.md": datePrefix + "Text {media}", "deploy/media/post/x/1.mp4": ""},
		"invalid date":         {"posts/x.md": badDatePost},
		"broken link":          {"pages/x.md": "[x]({%post:gone%})"},
		"invalid ID":           {"posts/x y.md": datePrefix + "Text", "posts/z.md": datePrefix + "[x](/post/x%20y.html)", "deploy/media/post/x y/1.mp4": ""},
		"large image":          {"posts/x.md": datePrefix + "Text {media}", "deploy/media/post/x/1.jpg": image},
		"large image, page":    {"pages/x.md": "Text {media}", "deploy/media/page/x/1.jpg": image},
		"unknown collection":   {"pages/x.md": "{collection:unknown}"},
		"collection in a post": {"posts/x.md": datePrefix + "{collection:unknown}"},
		"tags":                 {"posts/x.md": "---\ndate: 2026-01-01\ntags:\n  - One tag\n  - one Tag\n---\nText"},
		"collections":          {"posts/x.md": "---\ndate: 2026-01-01\ncollections:\n  My games:\n    - One item\n  my Games:\n    - one Item\n---\nText"},
		"orphaned media files": {"deploy/media/post/gone/1.mp4": "", "deploy/media/page/gone/sub/notes.txt": ""},
	} {
		t.Run(name, func(t *testing.T) {
			run := func(draft bool) (issues []string, fixed map[string]string) {
				t.Run(fmt.Sprintf("draft=%v", draft), func(t *testing.T) {
					config := newTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "deploy/media/post/a/1.mp4": ""})
					config.resizeOrigImages = true
					config.maxImgSize = 30
					for path, content := range files {
						if draft {
							path = draftPath(path)
						}
						if content == image {
							writeTestImage(t, path, 40, red, time.Now())
						} else {
							writeTestFile(t, path, content)
						}
					}
					output := captureOutput(t, func() { _inspect(config) })
					if (name == "nothing wrong") != strings.Contains(output, "no issues found") {
						t.Errorf("unexpected output:\n%s", output)
					}
					output = strings.NewReplacer("drafts/media/", "deploy/media/", "drafts/", "", " (draft)", "").Replace(output)
					for _, line := range strings.Split(output, "\n") {
						// the headers differ, and so does the number of times that something is parsed
						if line != "" && !strings.HasPrefix(line, " - content errors") && !strings.HasPrefix(line, " - parsing") {
							issues = append(issues, line)
						}
					}
					_inspect(config, commandInspectOptionFix)
					fixed = make(map[string]string)
					for path, content := range allFiles(t) {
						fixed[withoutDraftsDir(path)] = content
					}
				})
				slices.Sort(issues)
				return issues, fixed
			}
			published, fixedPublished := run(false)
			drafts, fixedDrafts := run(true)
			if !slices.Equal(published, drafts) {
				t.Errorf("published:\n%s\ndrafts:\n%s", strings.Join(published, "\n"), strings.Join(drafts, "\n"))
			}
			requireSameFiles(t, fixedPublished, fixedDrafts)
		})
	}
}

func TestInspectListsDraftsOnTheirOwn(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md":        "---\ndate: 2026-13-01\ntags:\n  - Same\n  - My tag\ncollections:\n  Games:\n    - One\n---\nText",
		"posts/b.md":        "---\ndate: 2026-01-01\ntags:\n  - my tag\n---\nText",
		"drafts/posts/d.md": "---\ndate: 2026-13-02\ntags:\n  - Same\n  - my Tag\n  - my tag\ncollections:\n  games:\n    - one\nmeta-collections:\n  - Nowhere\n---\nText",
		"drafts/pages/e.md": "{collection:unknown}", "drafts/posts/b.md": "[x]({%post:gone%})", "drafts/media/post/gone/1.jpg": "",
	})
	output := captureOutput(t, func() { _inspect(config) })
	for _, expected := range []string{
		"\n - content errors (the generate command will fail until these are fixed):\n\n   - posts/a.md: invalid date",
		"\n - content errors in drafts (the generate command isn't affected):\n\n   - drafts/posts/d.md: invalid date",
		"   - drafts/media/post/gone: orphaned media files (drafts/posts/gone.md doesn't exist): clean them up by running `mbgen cleanup media`",
		"   - drafts/pages/e.md: ",
		`post references an unknown meta collection: "Nowhere"`,
		`my-tag: "My tag", "my Tag" (draft), "my tag"` + "\n",
		`games: "Games", "games" (draft)` + "\n",
		`games/one: "One", "one" (draft)` + "\n",
	} {
		if strings.Count(output, expected) != 1 {
			t.Errorf("expected %q in:\n%s", expected, output)
		}
	}
	if strings.Contains(output, "Same") {
		t.Errorf("there's only one spelling of this one:\n%s", output)
	}
	if generated := generateSite(config); slices.ContainsFunc(generated, func(err string) bool { return strings.Contains(err, "gone") }) {
		t.Errorf("mistakes in drafts are none of its business, got %q", generated)
	}
}

func TestStatsCountDrafts(t *testing.T) {
	files := map[string]string{"posts/a.md": "---\ndate: 2026-01-01\ntags:\n  - T\n---\nText", "pages/p.md": "Text"}
	config := newTestSite(t, files)
	published := captureOutput(t, func() { _stats(config) })
	for _, path := range []string{"drafts/posts/d.md", "drafts/posts/e.md"} {
		writeTestFile(t, path, "---\ndate: 2026-13-01\ntags:\n  - U\n---\nText")
	}
	output := captureOutput(t, func() { _stats(config) })
	drafts := " - draft pages: 0\n - draft posts: 2\n"
	if strings.Contains(published, "draft") || strings.Count(output, drafts) != 1 || strings.Replace(output, drafts, "", 1) != published {
		t.Errorf("without drafts:\n%s\nwith drafts:\n%s", published, output)
	}
}

func TestCleanupWithDrafts(t *testing.T) {
	const thumb = ".jpg_10_thumb.jpg"
	files := map[string]string{
		"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text", "drafts/pages/e.md": "Text",
		// half-moved
		"deploy/media/post/d/half.mp4": "", "drafts/media/post/a/half.mp4": "",
		"deploy/media/post/a/1.mp4": "", "drafts/media/post/d/1.mp4": "", "drafts/media/own/1.mp4": "", "drafts/media/shared/1.mp4": "",
	}
	kept := slices.Collect(maps.Keys(files))
	orphaned := []string{"deploy/media/post/x/1.mp4", "drafts/media/post/x/1.mp4", "drafts/media/post/e/1.mp4", "drafts/media/page/d/1.mp4"}
	thumbs := []string{"deploy/media/post/a/1" + thumb, "drafts/media/post/d/1" + thumb, "drafts/media/page/e/1" + thumb, "deploy/media/shared/1" + thumb}
	for _, path := range slices.Concat(orphaned, thumbs) {
		files[path] = ""
	}
	for target, deleted := range map[string][]string{
		commandCleanupTargetMedia: orphaned, commandCleanupTargetThumbs: thumbs, commandCleanupTargetContent: nil, commandCleanupTargetSearch: nil,
	} {
		t.Run(target, func(t *testing.T) {
			config := newTestSite(t, files)
			before := allFiles(t)
			output := captureOutput(t, func() { _cleanup(config, target, commandCleanupOptionDryRun) })
			requireSameFiles(t, before, allFiles(t))
			for _, path := range deleted {
				if target == commandCleanupTargetMedia {
					path = path[:strings.LastIndex(path, "/")]
				}
				if !strings.Contains(filepath.ToSlash(output), ": "+path+"\n") {
					t.Errorf("%s is missing in:\n%s", path, output)
				}
			}
			if strings.Count(output, "[dry-run]") != len(deleted) {
				t.Errorf("expected %d files in:\n%s", len(deleted), output)
			}
			_cleanup(config, target)
			requireFiles(t, deleted, false)
			requireFiles(t, kept, true)
			if remaining := len(allFiles(t)); remaining != len(files)-len(deleted) {
				t.Errorf("expected %d files, got %d", len(files)-len(deleted), remaining)
			}
		})
	}
}

func TestDocumentedCommands(t *testing.T) {
	readme := readTestFile(t, "../../README.md")
	_, list, _ := strings.Cut(strings.TrimSpace(commandHelp.usage), "for:\n\n")
	listed := strings.Split(list, ", ")
	commands := getSupportedCommands()
	for name, command := range commands {
		if command.V2.description == "" || !strings.HasPrefix(command.V2.usage, "mbgen "+name) {
			t.Errorf("%s: needs a description and its usage", name)
		}
		if name != commandHelp.command && !slices.Contains(listed, name) {
			t.Errorf("%s: missing in the usage of `help`", name)
		}
		if name != commandVersion.command && !strings.Contains(readme, "$ mbgen "+name) {
			t.Errorf("%s: missing in the README", name)
		}
	}
	for _, name := range listed {
		if _, ok := commands[name]; !ok {
			t.Errorf("%s: there is no such command", name)
		}
	}
}

// Everywhere else, it would only bury the result.
func TestConfigIsOnlyPrintedWhereItMatters(t *testing.T) {
	commandTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "drafts/posts/d.md": datePrefix + "Text"})
	for _, test := range []struct {
		command      string
		printsConfig bool
		alsoPrinted  string
	}{
		{"generate", true, "deploy/post/a.html"},
		{"cleanup --dry-run", true, "cleanup"},
		{"inspect", true, "no issues found"},
		{"serve --unknown", true, "invalid serve command argument"},
		{"deploy", true, "no deploy path specified"},
		{"create post x", false, " - created: posts/x.md"},
		{"publish post d", false, " - published: posts/d.md"},
		{"unpublish post d", false, "drafts/posts/d.md"},
		{"stats", false, " - posts: 2"},
		{"theme activate unknown", false, "theme is not installed: unknown"},
		{"list", false, "[post] a"},
	} {
		result := runCommand(t, "", strings.Fields(test.command)...)
		if strings.Contains(result.stdout, "- config -") != test.printsConfig || !strings.Contains(result.stdout, test.alsoPrinted) {
			t.Errorf("%s: unexpected output:\n%s%s", test.command, result.stdout, result.stderr)
		}
	}
}
