package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/civil"
)

func sortPosts(posts []post, files map[string]os.FileInfo, config appConfig) {
	// also needed for sorting by time, as the order of posts with the same timestamp
	slices.SortStableFunc(posts, func(a, b post) int {
		return strings.Compare(b.Id, a.Id)
	})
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
			timestamps[p.Id] = fileCreationTime(filepath.Join(markdownDirPath(Post, p.draft), file.Name()), file)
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
