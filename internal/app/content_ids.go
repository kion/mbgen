package app

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

func validateContentId(id string) error {
	if !contentIdRegexp.MatchString(id) {
		return fmt.Errorf("invalid ID %q (only the letters a-z and A-Z, digits, '-', and '_' are allowed)", id)
	}
	return nil
}

func contentIdErrors(id string) []string {
	if err := validateContentId(id); err != nil {
		return []string{err.Error() + ": rename the file, or run `mbgen " + commandInspect.command + " " + commandInspectOptionFix + "`"}
	}
	return nil
}

func validIdFor(id string) string {
	return invalidContentIdCharsRegexp.ReplaceAllStringFunc(id, func(chars string) string {
		if utf8.RuneCountInString(chars) == 1 {
			return "-"
		}
		return "_"
	})
}

func markdownDirName(ceType contentEntityType) string {
	if ceType == Page {
		return markdownPagesDirName
	}
	return markdownPostsDirName
}

func contentMediaDirPath(ceType contentEntityType, id string) string {
	return filepath.Join(deployDirName, mediaDirName, strings.ToLower(ceType.String()), id)
}

func sharedMediaPath() string {
	return filepath.Join(deployDirName, mediaDirName, sharedMediaDirName)
}

func contentFileExists(ceType contentEntityType, id string) bool {
	return contentFileCheck(ceType)(id)
}

// contentFileCheck reads the dir only once, which matters when checking many files.
func contentFileCheck(ceType contentEntityType) func(id string) bool {
	ids := make(map[string]bool)
	for _, file := range listMarkdownFiles(markdownDirName(ceType)) {
		ids[contentIdOf(file.Name())] = true
	}
	return func(id string) bool {
		// some file systems find a file with a different spelling as well
		return ids[id] || fileExists(filepath.Join(markdownDirName(ceType), id+markdownFileExtension))
	}
}

func hasInvalidContentIds() bool {
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, file := range listMarkdownFiles(markdownDirName(ceType)) {
			if validateContentId(contentIdOf(file.Name())) != nil {
				return true
			}
		}
	}
	return false
}

func contentIdOf(fileName string) string {
	return strings.TrimSuffix(fileName, filepath.Ext(fileName))
}

func fixInvalidContentIds(config appConfig) {
	renamed := false
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, file := range listMarkdownFiles(markdownDirName(ceType)) {
			id := contentIdOf(file.Name())
			if validateContentId(id) == nil {
				continue
			}
			filePath := filepath.Join(markdownDirName(ceType), file.Name())
			newFilePath := filepath.Join(markdownDirName(ceType), validIdFor(id)+markdownFileExtension)
			if err := checkNewContentId(ceType, validIdFor(id)); err != nil {
				sprintln(" - [warning] " + filePath + " needs to be renamed by hand: " + err.Error())
				continue
			}
			// the media goes first, so that a running `--watch-reload` finds it in place when it notices the renamed file
			mediaDirPath := contentMediaDirPath(ceType, id)
			if dirExists(mediaDirPath) {
				renameFile(mediaDirPath, contentMediaDirPath(ceType, validIdFor(id)))
			}
			renameFile(filePath, newFilePath)
			// `generate` doesn't delete it
			deleteIfExists(filepath.Join(deployDirName, strings.ToLower(ceType.String()), id+contentFileExtension))
			renamed = true
			sprintln(" - renamed: " + filePath + " -> " + newFilePath)
			for _, path := range updateContentReferences(ceType, id, validIdFor(id), config) {
				sprintln("   - updated references in: " + path)
			}
		}
	}
	if renamed {
		sprintln(" - run `mbgen " + commandGenerate.command + "` to update the generated site")
	}
}

func checkNewContentId(ceType contentEntityType, id string) error {
	if strings.Trim(id, "-_") == "" {
		return errors.New("nothing but \"" + id + "\" would be left of its name")
	}
	filePath := filepath.Join(markdownDirName(ceType), id+markdownFileExtension)
	for _, path := range []string{filePath, contentMediaDirPath(ceType, id)} {
		if pathExists(path) {
			return errors.New(path + " already exists")
		}
	}
	return nil
}

// updateContentReferences returns the paths of the changed files.
func updateContentReferences(ceType contentEntityType, oldId string, newId string, config appConfig) []string {
	var changed []string
	regexps := contentReferenceRegexps(ceType, oldId, config.siteBaseURL)
	update := func(path string) {
		content := readDataFromFile(path)
		for _, re := range regexps {
			content = re.ReplaceAll(content, []byte("${1}"+newId+"${2}"))
		}
		if writeDataToFileIfChanged(path, content) {
			changed = append(changed, path)
		}
	}
	for _, dir := range []string{markdownPagesDirName, markdownPostsDirName} {
		for _, file := range listMarkdownFiles(dir) {
			update(filepath.Join(dir, file.Name()))
		}
	}
	if dirExists(includeDirName) {
		err := filepath.WalkDir(includeDirName, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && filepath.Ext(path) == templateFileExtension {
				update(path)
			}
			return err
		})
		check(err)
	}
	if ceType == Page && config.homePage == oldId {
		configContent := homePageOptionRegexp.ReplaceAllStringFunc(string(readDataFromFile(configFileName)), func(line string) string {
			return strings.Replace(line, oldId, newId, 1)
		})
		// not `writeConfig`: it would drop the comments
		if writeDataToFileIfChanged(configFileName, []byte(configContent)) {
			changed = append(changed, configFileName)
		}
	}
	return changed
}

func contentReferenceRegexps(ceType contentEntityType, id string, siteBaseURL string) []*regexp.Regexp {
	typeName := strings.ToLower(ceType.String())
	idPattern := "(?:" + regexp.QuoteMeta(id) + "|(?i:" + regexp.QuoteMeta(url.PathEscape(id)) + "))"
	// the same path may also be a part of an address of another site
	addressStart := `(?:^|[^\p{L}\p{N}_./%-])`
	if siteBaseURL != "" {
		addressStart += "(?:" + regexp.QuoteMeta(strings.TrimRight(siteBaseURL, "/")) + ")?"
	}
	return []*regexp.Regexp{
		regexp.MustCompile(`({%\s*(?i:` + typeName + `)\s*:\s*)` + idPattern + `(\s*%})`),
		regexp.MustCompile(`(` + addressStart + `/` + typeName + `/)` + idPattern + `(\` + contentFileExtension + `\b)`),
		regexp.MustCompile(`(` + addressStart + `/` + mediaDirName + `/` + typeName + `/)` + idPattern + `(/)`),
	}
}
