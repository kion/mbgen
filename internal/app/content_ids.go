package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type updatedFile struct {
	path    string
	content []byte
}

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

func hasInvalidContentIds() bool {
	return len(invalidContentIds(false)) > 0 || len(invalidContentIds(true)) > 0
}

func invalidContentIds(draft bool) []contentRef {
	var refs []contentRef
	for _, ceType := range []contentEntityType{Page, Post} {
		for _, file := range listMarkdownFiles(markdownDirPath(ceType, draft)) {
			if id := contentIdOf(file.Name()); validateContentId(id) != nil {
				refs = append(refs, contentRef{ceType, id})
			}
		}
	}
	return refs
}

func contentIdOf(fileName string) string {
	return strings.TrimSuffix(fileName, filepath.Ext(fileName))
}

func fixInvalidContentIds(config appConfig) {
	renamed := false
	for _, draft := range []bool{false, true} {
		for _, ref := range invalidContentIds(draft) {
			newRef := contentRef{ref.ceType, validIdFor(ref.id)}
			updates := updatedReferences(ref, newRef.id, config)
			if ref == (contentRef{Page, config.homePage}) {
				updates = append(updates, updatedHomePageOption(ref.id, newRef.id)...)
			}
			filePath := markdownFilePath(ref, draft)
			var changes fileChanges
			err := checkNewContentId(ref, newRef.id)
			if err == nil {
				if err = changes.moveContent(ref, draft, newRef, draft, updates, config); err != nil {
					err = errors.Join(err, changes.rollback())
				}
			}
			if err != nil {
				sprintln(" - [warning] " + filePath + " needs to be renamed by hand: " + err.Error())
				continue
			}
			if !draft {
				// `generate` doesn't delete it
				deleteIfExists(deployedPagePath(ref))
				renamed = true
			}
			sprintln(" - renamed: " + filePath + " -> " + markdownFilePath(newRef, draft))
			for _, path := range ownPageHeads(newRef, config) {
				sprintln("   - renamed: " + pathWithNewId(path, newRef, ref.id) + " -> " + path)
			}
			for _, update := range updates {
				sprintln("   - updated references in: " + pathWithNewId(update.path, ref, newRef.id))
			}
		}
	}
	if renamed {
		sprintln(" - run `mbgen " + commandGenerate.command + "` to update the generated site")
	}
}

func checkNewContentId(ref contentRef, newId string) error {
	if strings.Trim(newId, "-_") == "" {
		return errors.New("nothing but \"" + newId + "\" would be left of its name")
	}
	if contentStateOf(ref) == contentPublishedAndDraft {
		return errors.New(sameIdError(ref))
	}
	newRef := contentRef{ref.ceType, newId}
	for _, draft := range []bool{false, true} {
		for _, path := range []string{markdownFilePath(newRef, draft), mediaDirPath(newRef, draft)} {
			if pathExists(path) {
				return errors.New(path + " already exists")
			}
		}
	}
	return nil
}

// moveContent changes the markdown file last,
// so that a running `--watch-reload` finds everything else in place when it notices that one.
func (c *fileChanges) moveContent(from contentRef, fromDraft bool, to contentRef, toDraft bool, updates []updatedFile, config appConfig) error {
	if dir := mediaDirPath(from, fromDraft); dirExists(dir) {
		if err := c.move(dir, mediaDirPath(to, toDraft)); err != nil {
			return err
		}
	}
	filePath := markdownFilePath(from, fromDraft)
	var ownUpdates []updatedFile
	for _, update := range updates {
		if update.path == filePath {
			ownUpdates = append(ownUpdates, update)
		} else if err := c.write(update.path, update.content); err != nil {
			return err
		}
	}
	if from.id != to.id {
		for _, path := range ownPageHeads(from, config) {
			if err := c.move(path, pathWithNewId(path, from, to.id)); err != nil {
				return err
			}
		}
	}
	for _, update := range ownUpdates {
		if err := c.write(update.path, update.content); err != nil {
			return err
		}
	}
	return c.move(filePath, markdownFilePath(to, toDraft))
}

func ownPageHeads(ref contentRef, config appConfig) []string {
	var paths []string
	if ref.ceType == Page {
		for _, dir := range includeDirs(config) {
			if path := filepath.Join(dir, pageHeadIncludePrefix+ref.id+templateFileExtension); fileExists(path) {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

// pathWithNewId returns other paths than the ones of the page or post itself as they are.
func pathWithNewId(path string, ref contentRef, newId string) string {
	dir, fileName := filepath.Split(path)
	if ref.ceType == Page && fileName == pageHeadIncludePrefix+ref.id+templateFileExtension {
		return filepath.Join(dir, pageHeadIncludePrefix+newId+templateFileExtension)
	}
	if isMarkdownFileName(fileName) && contentIdOf(fileName) == ref.id {
		for _, draft := range []bool{false, true} {
			if filepath.Clean(dir) == markdownDirPath(ref.ceType, draft) {
				return markdownFilePath(contentRef{ref.ceType, newId}, draft)
			}
		}
	}
	return path
}

// updatedReferences only returns the files that have to change, and doesn't write them.
func updatedReferences(ref contentRef, newId string, config appConfig) []updatedFile {
	var updates []updatedFile
	regexps := contentReferenceRegexps(ref.ceType, ref.id, config.siteBaseURL)
	add := func(path string, oldContent []byte, regexps ...*regexp.Regexp) {
		content := oldContent
		for _, re := range regexps {
			content = re.ReplaceAll(content, []byte("${1}"+newId+"${2}"))
		}
		if !bytes.Equal(content, oldContent) {
			updates = append(updates, updatedFile{path, content})
		}
	}
	for _, draft := range []bool{false, true} {
		for _, ceType := range []contentEntityType{Page, Post} {
			contentRegexps := regexps
			if ceType == ref.ceType {
				contentRegexps = append(slices.Clone(regexps), siblingLinkRegexp(ref.id))
			}
			for _, file := range listMarkdownFiles(markdownDirPath(ceType, draft)) {
				path := filepath.Join(markdownDirPath(ceType, draft), file.Name())
				add(path, readDataFromFile(path), contentRegexps...)
			}
		}
	}
	if dirExists(includeDirName) {
		err := filepath.WalkDir(includeDirName, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && filepath.Ext(path) == templateFileExtension {
				add(path, readIncludeFile(path), regexps...)
			}
			return err
		})
		check(err)
	}
	return updates
}

// updatedHomePageOption doesn't use `writeConfig`, which would drop the comments.
func updatedHomePageOption(oldId string, newId string) []updatedFile {
	oldContent := readDataFromFile(configFileName)
	content := homePageOptionRegexp.ReplaceAllFunc(oldContent, func(line []byte) []byte {
		return bytes.Replace(line, []byte(oldId), []byte(newId), 1)
	})
	if bytes.Equal(content, oldContent) {
		return nil
	}
	return []updatedFile{{configFileName, content}}
}

func contentReferenceRegexps(ceType contentEntityType, id string, siteBaseURL string) []*regexp.Regexp {
	typeName := strings.ToLower(ceType.String())
	idPattern := contentIdPattern(id)
	site := ""
	if _, address, ok := strings.Cut(strings.TrimRight(siteBaseURL, "/"), "//"); ok {
		site = `(?i:(?:https?:)?//` + regexp.QuoteMeta(address) + `)?`
	}
	// the same path may also be a part of an address of another site
	addressStart := `(?:^|[^\p{L}\p{N}_./%-])(?:` + site + `/|(?:\.{1,2}/)*)`
	return []*regexp.Regexp{
		regexp.MustCompile(`({%\s*(?i:` + typeName + `)\s*:\s*)` + idPattern + `(\s*%})`),
		regexp.MustCompile(`(` + addressStart + typeName + `/)` + idPattern + `(\` + contentFileExtension + `\b)`),
		regexp.MustCompile(`(` + addressStart + mediaDirName + `/` + typeName + `/)` + idPattern + `(/)`),
	}
}

// siblingLinkRegexp is for `[text](id.html)`, which only leads to a page or post from another one of the same type.
// Unlike with a complete address, the same text is likely to appear elsewhere, so it has to be a link.
func siblingLinkRegexp(id string) *regexp.Regexp {
	return regexp.MustCompile(`(\](?:\(|:)\s*<?(?:\./)*)` + contentIdPattern(id) + `(\` + contentFileExtension + `\b)`)
}

func contentIdPattern(id string) string {
	return "(?:" + regexp.QuoteMeta(id) + "|(?i:" + regexp.QuoteMeta(url.PathEscape(id)) + "))"
}
