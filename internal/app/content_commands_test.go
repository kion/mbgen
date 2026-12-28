package app

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestCreateAsksForAnId(t *testing.T) {
	for name, test := range map[string]struct {
		input, id, reason string
		output            []string
	}{
		"until it's valid and free":   {"taken\nbad id\n\n  free \nmore\n", "free", "", []string{`post "taken" already exists`, `invalid ID "bad id"`}},
		"no answer":                   {"", "", "no post ID given", nil},
		"no answer after a wrong one": {"taken\n", "", "no post ID given", []string{`post "taken" already exists`}},
		"without a line break":        {"free", "free", "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			config := newTestSite(t, map[string]string{"posts/taken.md": "Text"})
			var ref contentRef
			var err error
			output := captureOutput(t, func() {
				ref, err = createFromInput(contentRef{Post, ""}, true, strings.NewReader(test.input), config)
			})
			if test.reason != "" {
				if err == nil || !strings.Contains(err.Error(), test.reason) {
					t.Errorf("expected %q, got: %v", test.reason, err)
				}
			} else if err != nil || ref != (contentRef{Post, test.id}) {
				t.Errorf("expected ID %q, got %q (%v)", test.id, ref.id, err)
			} else {
				requireFiles(t, []string{"drafts/posts/" + test.id + ".md"}, true)
			}
			for _, expected := range test.output {
				if !strings.Contains(output, expected) {
					t.Errorf("expected %q in:\n%s", expected, output)
				}
			}
			if cnt := len(filesIn(t, "posts", "drafts")); cnt > 2 {
				t.Errorf("too many files: %d", cnt)
			}
		})
	}

	config := newTestSite(t, map[string]string{"posts/taken.md": "Text", "posts/bad.md": badDatePost})
	for ref, reason := range map[contentRef]string{{Post, "taken"}: "already exists", {Post, "a b"}: "invalid ID"} {
		requireRefusedAndUnchanged(t, reason, func() error {
			_, err := createFromInput(ref, false, strings.NewReader("other\n"), config)
			return err
		})
	}
	// another ID wouldn't help
	requireRefusedAndUnchanged(t, "posts/bad.md: invalid date", func() error {
		_, err := createFromInput(contentRef{Post, ""}, false, strings.NewReader("x\ny\n"), config)
		return err
	})
}

func TestCreateCommand(t *testing.T) {
	commandTestSite(t, map[string]string{"posts/a.md": "Text"})
	for _, args := range [][]string{{"post", "x"}, {"page", "x"}, {"post", "y", "--draft"}, {"post", "--draft", "z"}, {"--draft", "post", "w"}} {
		result := runCommand(t, "", append([]string{"create"}, args...)...)
		if result.exitCode != 0 || !strings.Contains(result.stdout, " - created: ") {
			t.Errorf("%q: exit code %d:\n%s", args, result.exitCode, result.stdout)
		}
	}
	requireFiles(t, []string{"posts/x.md", "pages/x.md", "drafts/posts/y.md", "drafts/posts/z.md", "drafts/posts/w.md"}, true)

	if result := runCommand(t, "asked-for\n", "create", "post"); result.exitCode != 0 || !strings.Contains(result.stdout, " - created: posts/asked-for.md") {
		t.Errorf("exit code %d:\n%s", result.exitCode, result.stdout)
	}

	before := allFiles(t)
	for _, args := range [][]string{
		{}, {"--draft"}, {"video", "v"}, {"post", "v", "u"}, {"post", "v", "--drafts"}, {"post", "v", "--draft", "u"},
	} {
		if result := runCommand(t, "", append([]string{"create"}, args...)...); result.exitCode == 0 || !strings.Contains(result.stdout, "mbgen create <type>") {
			t.Errorf("%q must explain the usage:\n%s", args, result.stdout)
		}
	}
	for _, args := range [][]string{{"post", "x"}, {"post"}, {"post", "a b"}} {
		if result := runCommand(t, "", append([]string{"create"}, args...)...); result.exitCode == 0 {
			t.Errorf("%q must be refused:\n%s", args, result.stdout)
		}
	}
	requireSameFiles(t, before, allFiles(t))
	if pathExists("deploy/post") {
		t.Error("creating doesn't generate the site")
	}
}

func TestPublishCommand(t *testing.T) {
	commandTestSite(t, map[string]string{
		"drafts/posts/d.md": datePrefix + "Text", "drafts/pages/h.md": "Text", "include/page-head--h.html": "head", "drafts/posts/e.md": badDatePost,
		"posts/a.md": "---\ndate: 2026-01-01\ntitle: Title A\n---\n\nText", "drafts/posts/links.md": "---\ntitle: Plans\n---\n\n[x]({%page:h%})",
	})
	result := runCommand(t, "", "publish", "page", "h", "about")
	for _, expected := range []string{
		" - published: pages/about.md", " - links updated in:\n   - Plans\n", " - files renamed:\n   - include/page-head--h.html -> include/page-head--about.html\n", "run `mbgen deploy`",
	} {
		if !strings.Contains(result.stdout, expected) {
			t.Errorf("expected %q in:\n%s", expected, result.stdout)
		}
	}
	requireFiles(t, []string{"pages/about.md", "deploy/page/about.html", "deploy/post/a.html"}, true)

	result = runCommand(t, "", "publish", "post", "d")
	if result.exitCode != 0 || strings.Contains(result.stdout, "updated in") || strings.Contains(result.stdout, "renamed") {
		t.Errorf("exit code %d:\n%s", result.exitCode, result.stdout)
	}

	writeTestFile(t, "drafts/posts/f.md", datePrefix+"Text")
	before := allFiles(t)
	for reason, args := range map[string][]string{
		"mbgen publish <type>": {"post"}, "invalid content type": {"video", "f"}, "invalid publish command argument": {"post", "f", "--now"},
		"already published": {"post", "d"}, "doesn't exist": {"post", "gone"}, "invalid date": {"post", "e"}, "already exists": {"post", "f", "a"}, "invalid ID": {"post", "f", "a b"},
	} {
		if result := runCommand(t, "", append([]string{"publish"}, args...)...); result.exitCode == 0 || !strings.Contains(result.stdout, reason) {
			t.Errorf("%q: expected %q, got exit code %d:\n%s", args, reason, result.exitCode, result.stdout)
		}
	}
	requireSameFiles(t, before, allFiles(t))

	// the site isn't generated because of these, so publishing must not even start
	writeTestFile(t, "deploy/media/post/gone/1.jpg", "")
	before = allFiles(t)
	if result := runCommand(t, "", "publish", "post", "f"); result.exitCode == 0 || !strings.Contains(result.stdout, "orphaned media files") || strings.Contains(result.stdout, "parsing") {
		t.Errorf("must not even start, exit code %d:\n%s", result.exitCode, result.stdout)
	}
	requireSameFiles(t, before, allFiles(t))
}

func TestUnpublishCommand(t *testing.T) {
	commandTestSite(t, map[string]string{
		"posts/d.md": datePrefix + "Text", "posts/a.md": datePrefix + "Text", "posts/linked.md": datePrefix + "Text", "pages/p.md": "---\ntitle: About\n---\n\n[x]({%post:linked%})",
	})
	if result := runCommand(t, "", "unpublish", "post", "d"); result.exitCode != 0 || !strings.Contains(result.stdout, " - unpublished: drafts/posts/d.md") {
		t.Errorf("exit code %d:\n%s", result.exitCode, result.stdout)
	}
	requireFiles(t, []string{"drafts/posts/d.md", "deploy/post/a.html"}, true)
	requireFiles(t, []string{"posts/d.md", "deploy/post/d.html"}, false)
	before := allFiles(t)
	for reason, args := range map[string][]string{
		"mbgen unpublish <type>": {"post"}, "invalid unpublish command usage": {"post", "a", "b"}, "already a draft": {"post", "d"}, "doesn't exist": {"page", "a"}, "- About": {"post", "linked"},
	} {
		if result := runCommand(t, "", append([]string{"unpublish"}, args...)...); result.exitCode == 0 || !strings.Contains(result.stdout, reason) {
			t.Errorf("%q: expected %q, got exit code %d:\n%s", args, reason, result.exitCode, result.stdout)
		}
	}
	writeTestFile(t, "deploy/media/post/gone/1.jpg", "")
	before["deploy/media/post/gone/1.jpg"] = ""
	if result := runCommand(t, "", "unpublish", "post", "a"); result.exitCode == 0 || !strings.Contains(result.stdout, "orphaned media files") || strings.Contains(result.stdout, "parsing") {
		t.Errorf("must not even start, exit code %d:\n%s", result.exitCode, result.stdout)
	}
	requireSameFiles(t, before, allFiles(t))
}

func TestDeleteCommand(t *testing.T) {
	files := map[string]string{
		"posts/a.md": datePrefix + "Text {media}", "deploy/media/post/a/1.jpg": "", "deploy/media/post/a/2.jpg": "", "posts/b.md": datePrefix + "Text",
		"drafts/posts/d.md": "Text", "posts/linked.md": datePrefix + "Text", "pages/p.md": "---\ntitle: About\n---\n\n[x]({%post:linked%})",
	}
	const question = "can't be undone"
	for name, test := range map[string]struct {
		input    string
		args     []string
		deleted  []string
		expected []string
	}{
		"y":               {"y\n", []string{"post", "a"}, []string{"posts/a.md", "deploy/media/post/a/1.jpg"}, []string{question, " - posts/a.md", " - deploy/media/post/a/1.jpg", " - deploy/media/post/a/2.jpg", " - deleted: post \"a\"", "mbgen deploy"}},
		"yes":             {" YES \n", []string{"post", "a"}, []string{"posts/a.md", "deploy/media/post/a/1.jpg"}, []string{question}},
		"n":               {"n\n", []string{"post", "a"}, nil, []string{question, "nothing was deleted"}},
		"another answer":  {"post\ny\n", []string{"post", "a"}, nil, []string{question, "nothing was deleted"}},
		"no answer":       {"", []string{"post", "a"}, nil, []string{question, "nothing was deleted", "--yes"}},
		"without asking":  {"", []string{"post", "a", "--yes"}, []string{"posts/a.md", "deploy/media/post/a/1.jpg"}, []string{" - deleted: post \"a\""}},
		"flag first":      {"", []string{"--yes", "post", "a"}, []string{"posts/a.md"}, []string{" - deleted: post \"a\""}},
		"draft":           {"y\n", []string{"post", "d"}, []string{"drafts/posts/d.md"}, []string{question, "drafts/posts/d.md", " - deleted: post \"d\""}},
		"refused at once": {"y\n", []string{"post", "linked"}, nil, []string{"while others link to it:\n - About"}},
		"missing":         {"y\n", []string{"page", "a"}, nil, []string{"doesn't exist"}},
		"no ID":           {"y\n", []string{"post", "--yes"}, nil, []string{"mbgen delete <type> <id>"}},
		"two IDs":         {"y\n", []string{"post", "a", "b"}, nil, []string{"mbgen delete <type> <id>"}},
		"unknown flag":    {"y\n", []string{"post", "a", "--force"}, nil, []string{"mbgen delete <type> <id>"}},
	} {
		t.Run(name, func(t *testing.T) {
			commandTestSite(t, files)
			requireErrorsContaining(t, generateSite(readConfig()))
			before := allFiles(t)
			result := runCommand(t, test.input, append([]string{"delete"}, test.args...)...)
			if succeeded := result.exitCode == 0; succeeded != (test.deleted != nil) {
				t.Errorf("unexpected exit code %d:\n%s", result.exitCode, result.stdout)
			}
			for _, expected := range test.expected {
				if !strings.Contains(result.stdout, expected) {
					t.Errorf("expected %q in:\n%s", expected, result.stdout)
				}
			}
			if !slices.Contains(test.expected, question) && strings.Contains(result.stdout, question) {
				t.Errorf("must not ask:\n%s", result.stdout)
			}
			requireFiles(t, test.deleted, false)
			if test.deleted == nil {
				requireSameFiles(t, before, allFiles(t))
			}
			if name == "draft" {
				delete(before, "drafts/posts/d.md")
				requireSameFiles(t, before, allFiles(t))
				if strings.Contains(result.stdout, "generating") || strings.Contains(result.stdout, "mbgen deploy") {
					t.Errorf("a draft is neither generated nor deployed:\n%s", result.stdout)
				}
			} else if test.deleted != nil && (fileExists("deploy/post/a.html") || strings.Contains(readTestFile(t, "deploy/index.html"), "/post/a.html")) {
				t.Error("the site must be generated without it")
			}
		})
	}
}

func TestDeleteCommandReportsContentErrors(t *testing.T) {
	commandTestSite(t, map[string]string{"posts/a.md": datePrefix + "Text", "deploy/media/post/gone/1.jpg": ""})
	result := runCommand(t, "", "delete", "post", "a", "--yes")
	if result.exitCode == 0 || !strings.Contains(result.stdout, "post \"a\" is deleted, but the site was not regenerated because of content errors:\n - ") {
		t.Errorf("exit code %d:\n%s", result.exitCode, result.stdout)
	}
	requireFiles(t, []string{"posts/a.md"}, false)
	requireFiles(t, []string{"deploy/media/post/gone/1.jpg"}, true)
}

func TestContentList(t *testing.T) {
	text := func(date string) string { return "---\ndate: " + date + "\n---\n\nText" }
	config := newTestSite(t, map[string]string{
		"pages/sample-page-1.md": "Text", "drafts/pages/sample-page-2.md": "Text",
		"posts/sample-post-1.md": text("2026-01-03"), "drafts/posts/sample-post-2.md": text("2026-01-01"), "posts/sample-post-3.md": text("2026-01-02"),
	})
	for by, orders := range map[string]map[string][]string{
		sortByFileName: {
			sortOrderDesc: {"[post] sample-post-3", "[post] sample-post-2 (draft)", "[post] sample-post-1"},
			sortOrderAsc:  {"[post] sample-post-1", "[post] sample-post-2 (draft)", "[post] sample-post-3"},
		},
		sortByDateTime: {
			sortOrderDesc: {"[post] sample-post-1", "[post] sample-post-3", "[post] sample-post-2 (draft)"},
			sortOrderAsc:  {"[post] sample-post-2 (draft)", "[post] sample-post-3", "[post] sample-post-1"},
		},
	} {
		for order, posts := range orders {
			config.sortPostsBy, config.sortPostsOrder = by, order
			pages := []string{"[page] sample-page-1", "[page] sample-page-2 (draft)"}
			for options, expected := range map[contentListOptions][]string{
				{}:                                  slices.Concat(pages, posts),
				{pagesOnly: true}:                   pages,
				{postsOnly: true}:                   posts,
				{draftsOnly: true}:                  {pages[1], "[post] sample-post-2 (draft)"},
				{draftsOnly: true, pagesOnly: true}: {pages[1]},
				{draftsOnly: true, postsOnly: true}: {"[post] sample-post-2 (draft)"},
			} {
				if list := contentList(options, config, getResourceLoader(config)); !slices.Equal(list, expected) {
					t.Errorf("%s, %s, %+v: expected %q, got %q", by, order, options, expected, list)
				}
			}
		}
	}
}

func TestContentListWithMistakes(t *testing.T) {
	config := newTestSite(t, map[string]string{
		"posts/a.md": datePrefix + "Text", "posts/bad.md": badDatePost, "posts/b c.md": "Text", "posts/both.md": "[x]({%post:gone%})",
		"drafts/posts/both.md": "Text", "drafts/posts/bad2.md": badDatePost,
		"pages/b.md": "[x]({%post:gone%})", "drafts/pages/a.md": "Text", "drafts/pages/c.md": "Text",
	})
	if pages := contentList(contentListOptions{pagesOnly: true}, config, getResourceLoader(config)); !slices.Equal(pages, []string{"[page] a (draft)", "[page] b", "[page] c (draft)"}) {
		t.Errorf("must be sorted by ID, got %q", pages)
	}
	config.sortPostsBy = sortByDateTime
	list := contentList(contentListOptions{postsOnly: true}, config, getResourceLoader(config))
	slices.Sort(list)
	expected := []string{"[post] a", "[post] b c", "[post] bad", "[post] bad2 (draft)", "[post] both", "[post] both (draft)"}
	if !slices.Equal(list, expected) {
		t.Errorf("expected %q, got %q", expected, list)
	}
}

func TestListPrintsNothingElse(t *testing.T) {
	commandTestSite(t, map[string]string{"pages/p.md": "Text", "posts/a.md": "Text", "drafts/posts/d.md": "Text"})
	configLines := strings.Split(readTestFile(t, configFileName), "\n")
	configLines = slices.DeleteFunc(configLines, func(line string) bool { return strings.HasPrefix(line, "sortPostsBy") })
	writeTestFile(t, configFileName, strings.Join(configLines, "\n")+"\nsortPostsBy: nonsense\n")
	before := allFiles(t)
	for args, expected := range map[string]string{
		"":                           "[page] p\n[post] d (draft)\n[post] a\n",
		"--posts-only":               "[post] d (draft)\n[post] a\n",
		"--pages-only":               "[page] p\n",
		"--drafts-only":              "[post] d (draft)\n",
		"--drafts-only --pages-only": "",
	} {
		result := runCommand(t, "", append([]string{"list"}, strings.Fields(args)...)...)
		if result.exitCode != 0 || result.stdout != expected || result.stderr != "" {
			t.Errorf("%q: expected %q, got exit code %d, %q, %q", args, expected, result.exitCode, result.stdout, result.stderr)
		}
	}
	for args, reason := range map[string]string{
		"--posts-only --pages-only": "can't be used together", "--drafts": "invalid list command argument: --drafts", "post": "invalid list command argument: post",
		"--drafts-only --posts-only --pages-only": "invalid list command usage",
	} {
		result := runCommand(t, "", append([]string{"list"}, strings.Fields(args)...)...)
		if result.exitCode != 1 || result.stdout != "" || !strings.Contains(result.stderr, reason) || !strings.Contains(result.stderr, "mbgen list [") {
			t.Errorf("%q: expected %q, got exit code %d, %q, %q", args, reason, result.exitCode, result.stdout, result.stderr)
		}
	}
	requireSameFiles(t, before, allFiles(t))
	deleteFile(configFileName)
	if result := runCommand(t, "", "list"); result.exitCode != 1 || result.stdout != "" || !strings.Contains(result.stderr, configFileName+" not found") {
		t.Errorf("got exit code %d, %q, %q", result.exitCode, result.stdout, result.stderr)
	}
	if result := runCommand(t, "", "help", "list"); result.exitCode != 0 || !strings.Contains(result.stdout, "mbgen list [") {
		t.Errorf("got exit code %d, %q", result.exitCode, result.stdout)
	}
}

// See TestCreate for creating, where the time is a different one.
func TestCommandsAndButtonsGiveTheSameResult(t *testing.T) {
	files := map[string]string{
		"posts/a.md": datePrefix + "[p]({%page:p%})", "pages/p.md": "Text", "posts/b.md": datePrefix + "Text {media}", "deploy/media/post/b/1.jpg": "b",
		"drafts/posts/d.md": datePrefix + "Text {media} [q]({%page:p%})", "drafts/media/post/d/1.jpg": "d",
		"drafts/pages/q.md": "Text", "include/page-head--q.html": "head", "drafts/posts/links.md": datePrefix + "[x]({%post:d%}) [q]({%page:q%})",
	}
	for command, url := range map[string]string{
		"publish post d":            "/admin-publish?type=post&id=d",
		"publish post d new":        "/admin-publish?type=post&id=d&newId=new",
		"publish page q new":        "/admin-publish?type=page&id=q&newId=new",
		"unpublish post b":          "/admin-unpublish?type=post&id=b",
		"publish post d a":          "/admin-publish?type=post&id=d&newId=a",
		"unpublish page p":          "/admin-unpublish?type=page&id=p",
		"create post d":             "/admin-create?type=post&id=d",
		"publish post links":        "/admin-publish?type=post&id=links",
		"unpublish post nonsense":   "/admin-unpublish?type=post&id=nonsense",
		"create post a..b --draft":  "/admin-create?type=post&id=a..b&draft=true",
		"publish page q index.html": "/admin-publish?type=page&id=q&newId=index.html",
		"delete post b --yes":       "/admin-delete?type=post&id=b",
		"delete post links --yes":   "/admin-delete?type=post&id=links",
		"delete post d --yes":       "/admin-delete?type=post&id=d",
		"delete page p --yes":       "/admin-delete?type=page&id=p",
	} {
		t.Run(command, func(t *testing.T) {
			var results []map[string]string
			for _, change := range []func(config appConfig) bool{
				func(config appConfig) bool {
					return adminRequest(t, config, http.MethodPost, url, "").Code < http.StatusBadRequest
				},
				func(config appConfig) bool { return runCommand(t, "", strings.Fields(command)...).exitCode == 0 },
			} {
				t.Run(fmt.Sprintf("button=%v", len(results) == 0), func(t *testing.T) {
					commandTestSite(t, files)
					config := readConfig()
					requireErrorsContaining(t, generateSite(config))
					resetServerState()
					succeeded := change(config)
					result := allFiles(t)
					result["succeeded"] = fmt.Sprint(succeeded)
					results = append(results, result)
				})
			}
			requireSameFiles(t, results[0], results[1])
		})
	}
}
