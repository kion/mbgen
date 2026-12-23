package app

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"cloud.google.com/go/civil"
)

// sortPosts expects the posts sorted by file name, descending:
// that is also the order of posts with the same timestamp.
func sortPosts(posts []post, files map[string]os.FileInfo, config appConfig) {
	if config.sortPostsBy == sortByDateTime {
		sortPostsByDateTime(posts, files)
	}
	if config.sortPostsOrder == sortOrderAsc {
		slices.Reverse(posts)
	}
}

func sortedPosts(posts []post, files map[string]os.FileInfo, config appConfig) []post {
	posts = slices.Clone(posts)
	sortPosts(posts, files, config)
	return posts
}

func sortPostsByDateTime(posts []post, files map[string]os.FileInfo) {
	timestamps := make(map[string]time.Time, len(posts))
	for _, p := range posts {
		if p.Date.IsZero() {
			file := files[p.Id]
			timestamps[p.Id] = fileCreationTime(filepath.Join(markdownPostsDirName, file.Name()), file)
		} else {
			timestamps[p.Id] = civil.DateTime{Date: p.Date, Time: p.Time}.In(time.Local)
		}
	}
	slices.SortStableFunc(posts, func(a, b post) int {
		return timestamps[b.Id].Compare(timestamps[a.Id])
	})
}

// newestPostsFirst is for feeds: these only contain the first posts,
// so new ones would never show up in ascending order.
func newestPostsFirst(posts []post, config appConfig) []post {
	if config.sortPostsOrder == sortOrderAsc {
		posts = slices.Clone(posts)
		slices.Reverse(posts)
	}
	return posts
}
