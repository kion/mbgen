package app

import (
	"time"
)

type pageEntityCacheData struct {
	modTime time.Time
	page    page
}

type postEntityCacheData struct {
	modTime time.Time
	post    post
}

var pageCacheData = make(map[string]pageEntityCacheData)

var postCacheData = make(map[string]postEntityCacheData)

func addContentEntityToCache(fileName string, modTime time.Time, ce contentEntity) {
	switch ce.ContentEntityType() {
	case Page:
		pageCacheData[contentIdOf(fileName)] = pageEntityCacheData{
			modTime: modTime,
			page:    ce.(page),
		}
	case Post:
		postCacheData[contentIdOf(fileName)] = postEntityCacheData{
			modTime: modTime,
			post:    ce.(post),
		}
	}
}

func getContentEntityFromCache(ceType contentEntityType, fileName string, modTime time.Time) contentEntity {
	switch ceType {
	case Page:
		if data, ok := pageCacheData[contentIdOf(fileName)]; ok {
			if data.modTime == modTime {
				return data.page
			}
		}
	case Post:
		if data, ok := postCacheData[contentIdOf(fileName)]; ok {
			if data.modTime == modTime {
				return data.post
			}
		}
	}
	return nil
}

func removeContentEntityFromCache(ceType contentEntityType, fileName string) {
	switch ceType {
	case Page:
		delete(pageCacheData, contentIdOf(fileName))
	case Post:
		delete(postCacheData, contentIdOf(fileName))
	}
}

// clearParserCache is for changes that may affect any page or post, e.g. of shared media files:
// content that refers to a missing file can't be told from the rest.
func clearParserCache() {
	clear(pageCacheData)
	clear(postCacheData)
}
