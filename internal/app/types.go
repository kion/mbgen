package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"maps"
	"slices"
	"strings"

	"cloud.google.com/go/civil"
)

type pngCompressionLevel string

const (
	DefaultCompression pngCompressionLevel = "DefaultCompression"
	NoCompression      pngCompressionLevel = "NoCompression"
	BestSpeed          pngCompressionLevel = "BestSpeed"
	BestCompression    pngCompressionLevel = "BestCompression"
)

func (p pngCompressionLevel) String() string {
	return string(p)
}

func pngCompressionLevelFromString(level string) pngCompressionLevel {
	switch strings.ToLower(level) {
	case strings.ToLower(NoCompression.String()):
		return NoCompression
	case strings.ToLower(BestSpeed.String()):
		return BestSpeed
	case strings.ToLower(BestCompression.String()):
		return BestCompression
	case strings.ToLower(DefaultCompression.String()):
		return DefaultCompression
	}
	return ""
}

func (p pngCompressionLevel) Value() png.CompressionLevel {
	switch p {
	case NoCompression:
		return png.NoCompression
	case BestSpeed:
		return png.BestSpeed
	case BestCompression:
		return png.BestCompression
	}
	return png.DefaultCompression
}

func pngCompressionLevelStringValues() []string {
	return []string{NoCompression.String(), BestSpeed.String(), BestCompression.String(), DefaultCompression.String()}
}

type appConfig struct {
	siteBaseURL                   string
	siteName                      string
	siteDescription               string
	theme                         string
	homePage                      string
	generateArchive               bool
	generateTagIndex              bool
	generateCollectionIndex       bool
	generateFeeds                 []string
	feedPostCnt                   int
	feedPostViewOnWebsiteLinkText string
	enableSearch                  bool
	pageSize                      int
	sortPostsBy                   string
	sortPostsOrder                string
	resizeOrigImages              bool
	maxImgSize                    int
	useThumbs                     bool
	thumbSizes                    []int
	thumbThreshold                float64
	jpegQuality                   int
	pngCompressionLevel           pngCompressionLevel
	serveHost                     string
	servePort                     int
	deployPath                    string
	deployHost                    string
	deployUsername                string
}

type appCommandDescriptor struct {
	command     string
	description string
	usage       string
	reqConfig   bool
	reqArgCnt   int
	optArgCnt   int
	// for commands that do different things depending on the config
	printConfig bool
	quiet       bool // see the variable with that name
}

type appCommand func(config appConfig, commandArgs ...string)

type contentEntityType int

const (
	UndefinedContentEntityType contentEntityType = iota
	Page
	Post
)

func (c contentEntityType) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.ToLower(c.String()))
}

func (c contentEntityType) Page() bool {
	return c == Page
}

func (c contentEntityType) Post() bool {
	return c == Post
}

func (c contentEntityType) String() string {
	switch c {
	case Page:
		return "Page"
	case Post:
		return "Post"
	}
	panic("Undefined Content Entity Type")
}

func contentEntityTypeFromString(typeName string) contentEntityType {
	switch strings.ToLower(typeName) {
	case strings.ToLower(Page.String()):
		return Page
	case strings.ToLower(Post.String()):
		return Post
	}
	return UndefinedContentEntityType
}

type contentRef struct {
	ceType contentEntityType
	id     string
}

func (ref contentRef) String() string {
	return fmt.Sprintf("%s %q", strings.ToLower(ref.ceType.String()), ref.id)
}

type templateContent struct {
	EntityType contentEntityType
	Title      string
	FileName   string
	Content    any
	Config     map[string]any
}

type mediaType int

const (
	UndefinedMediaType mediaType = iota
	Image
	Video
)

func (m mediaType) Image() bool {
	return m == Image
}

func (m mediaType) Video() bool {
	return m == Video
}

type thumb struct {
	Uri  string
	Size int
}

type media struct {
	Type    mediaType
	Uri     string
	Caption string
	thumbs  []thumb
}

func (m media) SrcSet() string {
	minThumbSize := defaultThumbSizes[0]
	maxThumbSize := defaultThumbSizes[len(defaultThumbSizes)-1]
	var srcSet []string
	for _, thumb := range m.thumbs {
		srcSet = append(srcSet, fmt.Sprintf("%s %dw", thumb.Uri, thumb.Size))
		if thumb.Size < minThumbSize {
			minThumbSize = thumb.Size
		}
		if thumb.Size > maxThumbSize {
			maxThumbSize = thumb.Size
		}
	}
	srcSet = append(srcSet, fmt.Sprintf("%s %dw", m.Uri, maxThumbSize+(minThumbSize+maxThumbSize)/2))
	return strings.Join(srcSet, ", ")
}

func (m media) ThumbUri(sizeIdx int) string {
	return m.thumbs[sizeIdx-1].Uri
}

type searchData struct {
	TypeId  string
	Content string
}

type contentEntity interface {
	ContentEntityType() contentEntityType
	EntityId() string
}

type page struct {
	Id             string
	Title          string
	Body           string
	Media          []media
	MetaCollection string   // meta collection defined by this page (raw title from the `meta-collection` frontmatter key)
	CollectionRefs []string // normalized URIs of collections embedded via `{collection:...}` directives (deduplicated)
	SearchData     searchData
	Warnings       []string // content-directive warnings (malformed captions, unmatched media names, unparsed directives)
	Errors         []string // content mistakes that prevent the site from being generated
	skipProcessing bool
	draft          bool
}

func (p page) ContentEntityType() contentEntityType {
	return Page
}

func (p page) EntityId() string {
	return p.Id
}

func (p page) sourcePath() string {
	return markdownFilePath(contentRef{Page, p.Id}, p.draft)
}

// postCollectionRef is a single collection item reference declared in post frontmatter;
// Collection/Item hold the raw titles as written (URIs are derived via normalizeURIString),
// MediaRefs holds the raw item image references as written (in order, extensions optional),
// Media holds the corresponding resolved images
// — populated by resolveCollectionMedia (see collections.go)
// once all posts are parsed, since references may resolve
// via the media dirs of other posts referencing the same item
type postCollectionRef struct {
	Collection string
	Item       string
	MediaRefs  []string
	Media      []media
}

type postCollectionItemLink struct {
	Title string
	URI   string
}

// postCollectionGroup is the per-collection view of a post's collection refs,
// used by the post footer back-links template;
// for meta collection groups, Link points to the defining page and Items is always empty
type postCollectionGroup struct {
	Title string
	URI   string
	Link  string
	Items []postCollectionItemLink
}

type post struct {
	Id              string
	Date            civil.Date
	Time            civil.Time
	Title           string
	Body            string
	FeedContent     string // cleaned markdown content for feed generation (directives removed)
	Tags            []string
	Collections     []postCollectionRef
	MetaCollections []string // referenced meta collection titles (raw, from the `meta-collections` frontmatter key)
	SearchData      searchData
	Warnings        []string // content-directive warnings (malformed captions, unmatched media names, unparsed directives)
	Errors          []string // content mistakes that prevent the site from being generated
	skipProcessing  bool
	draft           bool
	// kept for feeds, because the file may have a newer version than the one that is shown
	rawContent string
	// site-wide "<collection-uri>/<item-uri>" -> distinct referencing post count,
	// populated during processing (from the aggregated collections model) for footer rendering
	collItemPostCnt map[string]int
	// resolved meta collection footer groups (links to the defining pages), populated during processing
	metaCollGroups []postCollectionGroup
}

func (p post) ContentEntityType() contentEntityType {
	return Post
}

func (p post) EntityId() string {
	return p.Id
}

func (p post) sourcePath() string {
	return markdownFilePath(contentRef{Post, p.Id}, p.draft)
}

// CollectionGroups groups the post's collection refs by collection for footer back-link rendering,
// preserving ref order and deduplicating items by URI;
// resolved meta collection groups (populated during processing)
// are prepended before the regular collection groups
func (p post) CollectionGroups() []postCollectionGroup {
	var groups []postCollectionGroup
	groupIdx := map[string]int{}
	seenItems := map[string]struct{}{}
	for _, ref := range p.Collections {
		collUri := normalizeURIString(ref.Collection)
		itemUri := normalizeURIString(ref.Item)
		if collUri == "" || itemUri == "" {
			continue
		}
		gi, ok := groupIdx[collUri]
		if !ok {
			groups = append(groups, postCollectionGroup{
				Title: ref.Collection,
				URI:   collUri,
				Link:  "/" + deployCollectionsDirName + "/" + collUri + "/",
			})
			gi = len(groups) - 1
			groupIdx[collUri] = gi
		}
		key := collUri + "/" + itemUri
		if _, ok := seenItems[key]; ok {
			continue
		}
		seenItems[key] = struct{}{}
		// an item link is redundant when this post is the only one referencing the item —
		// the collection link alone is rendered then (a nil map means no count data; keep all items)
		if p.collItemPostCnt != nil && p.collItemPostCnt[key] <= 1 {
			continue
		}
		groups[gi].Items = append(groups[gi].Items, postCollectionItemLink{Title: ref.Item, URI: itemUri})
	}
	// meta collection groups come first; build a fresh slice so the shared
	// metaCollGroups backing array is never mutated by the append
	all := make([]postCollectionGroup, 0, len(p.metaCollGroups)+len(groups))
	all = append(all, p.metaCollGroups...)
	return append(all, groups...)
}

func (p post) HasDateOrTime() bool {
	return !p.Date.IsZero() || !p.Time.IsZero()
}

func (p post) FmtDate() string {
	if !p.Date.IsZero() {
		return p.Date.String()
	}
	return ""
}

func (p post) FmtTime() string {
	if !p.Time.IsZero() {
		t := p.Time.String()
		if strings.HasSuffix(t, ":00") {
			t, _ = strings.CutSuffix(t, ":00")
		}
		return t
	}
	return ""
}

type tuple2[T1, T2 any] struct {
	V1 T1
	V2 T2
}

type resourceLoader struct {
	config       appConfig
	loadTemplate func(templateFileName string) ([]byte, error)
	loadInclude  func(includeFileName string, level templateIncludeLevel) ([]byte, error)
}

type titlesByURI map[string]map[string]struct{}

func (t titlesByURI) add(uri string, title string) {
	if t[uri] == nil {
		t[uri] = map[string]struct{}{}
	}
	t[uri][title] = struct{}{}
}

func (t titlesByURI) duplicates() map[string][]string {
	dupes := map[string][]string{}
	for uri, titles := range t {
		if len(titles) > 1 {
			dupes[uri] = slices.Sorted(maps.Keys(titles))
		}
	}
	return dupes
}

type stats struct {
	pageCnt     int
	postCnt     int
	tagCnt      int
	collCnt     int
	collItemCnt int
	genCnt      int
	drafts      []contentRef
}

type watchReloadData struct {
	Type *contentEntityType `json:"type,omitempty"`
	Id   string             `json:"id,omitempty"`
	Op   dirWatchOp         `json:"op"`
	// changes made while there were content errors are not limited to a single entry,
	// so it takes a full reload to show them
	Reload bool `json:"reload,omitempty"`
}

type imageThumbnailHandler func(mediaDirPath string, config appConfig)

type dirWatchOp string

const (
	dirWatchOpCreate dirWatchOp = "create"
	dirWatchOpUpdate dirWatchOp = "update"
	dirWatchOpRename dirWatchOp = "rename"
	dirWatchOpDelete dirWatchOp = "delete"
)

type dirWatchEvent struct {
	filePath         string
	originalFilePath *string
	op               dirWatchOp
	isDir            bool
}

type dirWatchHandler func(dwEvent dirWatchEvent)
