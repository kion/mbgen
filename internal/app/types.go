package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"regexp"
	"strings"
	"time"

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
		return BestCompression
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
}

type appCommand func(config appConfig, commandArgs ...string)

type templateIncludeType int

const (
	UndefinedTemplateIncludeType templateIncludeType = iota
	Template
	Content
)

func (t templateIncludeType) String() string {
	switch t {
	case Template:
		return "Template"
	case Content:
		return "Content"
	}
	panic("Undefined Template Include Type")
}

type templateIncludeLevel int

const (
	UndefinedTemplateIncludeLevel templateIncludeLevel = iota
	Global
	Theme
)

func (t templateIncludeLevel) String() string {
	switch t {
	case Global:
		return "global"
	case Theme:
		return "theme"
	}
	panic("Unknown Template Include Level")
}

type templateInclude struct {
	includeType templateIncludeType
	placeholder string
	fileName    string
}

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

type templateContent struct {
	EntityType contentEntityType
	Title      string
	FileName   string
	Content    any
	Config     map[string]any
}

type contentDirectiveData struct {
	Text                string
	Media               []media
	EmbeddedMedia       *embeddedMedia
	Props               map[string]string
	Columns             []colData
	GridTemplateColumns string
}

type colsBlock struct {
	ph       string
	weights  string
	inner    string
	original string
}

type colData struct {
	Body  string
	Align string
}

func (c contentDirectiveData) Images() []media {
	return c.filterMediaByType(Image)
}

func (c contentDirectiveData) Videos() []media {
	return c.filterMediaByType(Video)
}

func (c contentDirectiveData) filterMediaByType(mType mediaType) []media {
	var mList []media
	for _, m := range c.Media {
		if m.Type == mType {
			mList = append(mList, m)
		}
	}
	return mList
}

type pagerData struct {
	CurrPageNum   int
	TotalPageCnt  int
	PageUriPrefix string
	IndexPageUri  string
}

type embeddedMediaType int

const (
	UndefinedEmbeddedMediaType embeddedMediaType = iota
	YouTube
	Vimeo
)

var embeddedMediaTypes = /* const */ []embeddedMediaType{YouTube, Vimeo}

var embeddedMediaTypeRegexp = /* const */ map[embeddedMediaType]*regexp.Regexp{
	YouTube: regexp.MustCompile(`(?i)(youtu\.be/|youtube\.com/watch\?v=)([\w_-]+)`),
	Vimeo:   regexp.MustCompile(`(?i)vimeo\.com/([\w_-]+)`),
}

func (c embeddedMediaType) String() string {
	switch c {
	case YouTube:
		return "youtube"
	case Vimeo:
		return "vimeo"
	}
	panic("Undefined Embedded Media Type")
}

func (c embeddedMediaType) getCode(url string) string {
	var codeGroup int
	switch c {
	case YouTube:
		codeGroup = 2
	case Vimeo:
		codeGroup = 1
	default:
		panic("Undefined Embedded Media Type")
	}
	emm := embeddedMediaTypeRegexp[c].FindStringSubmatch(url)
	if emm != nil {
		return emm[codeGroup]
	}
	return ""
}

type embeddedMedia struct {
	MediaType embeddedMediaType
	Code      string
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
	Warnings       []string // content-directive warnings (malformed captions, unparsed directives)
	Errors         []string // content mistakes that prevent the site from being generated
	skipProcessing bool
}

func (p page) ContentEntityType() contentEntityType {
	return Page
}

func (p page) EntityId() string {
	return p.Id
}

// collectionItemData is the aggregated view of a single collection item across all posts referencing it
type collectionItemData struct {
	Title   string  // display title (first-seen, i.e. from the first referencing post)
	URI     string  // normalized URI segment within the collection
	PostCnt int     // number of distinct posts referencing this item
	Media   []media // all item images across posts, deduped by URI, in the order of the posts
}

// collectionData is the aggregated view of a collection across all posts referencing its items
type collectionData struct {
	Title   string               // display title (first-seen, i.e. from the first referencing post)
	URI     string               // normalized URI segment under the collections dir
	Items   []collectionItemData // ordered by first appearance
	PostCnt int                  // number of distinct posts referencing any item of this collection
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
	Warnings        []string // content-directive warnings (malformed captions, unparsed directives)
	Errors          []string // content mistakes that prevent the site from being generated
	skipProcessing  bool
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

type archiveIndexData struct {
	YearData []archiveYearData
}

type archiveYearData struct {
	Year      int
	MonthData []archiveMonthData
}

type archiveMonthData struct {
	Month   time.Month
	PostCnt int
}

type tuple2[T1, T2 any] struct {
	V1 T1
	V2 T2
}

type mapItem struct {
	Key, Value interface{}
}

type mapSlice []mapItem

func (ms mapSlice) MarshalJSON() ([]byte, error) {
	buf := &bytes.Buffer{}
	buf.Write([]byte{'{'})
	for i, mi := range ms {
		b, err := json.Marshal(&mi.Value)
		if err != nil {
			return nil, err
		}
		buf.WriteString(fmt.Sprintf("%q:", fmt.Sprintf("%v", mi.Key)))
		buf.Write(b)
		if i < len(ms)-1 {
			buf.Write([]byte{','})
		}
	}
	buf.Write([]byte{'}'})
	return buf.Bytes(), nil
}

type resourceLoader struct {
	config       appConfig
	loadTemplate func(templateFileName string) ([]byte, error)
	loadInclude  func(includeFileName string, level templateIncludeLevel) ([]byte, error)
}

type tagData struct {
	Title string
	URI   string
	Count int
	Ratio float64
}

type stats struct {
	pageCnt     int
	postCnt     int
	tagCnt      int
	collCnt     int
	collItemCnt int
	genCnt      int
}

type watchReloadData struct {
	Type *contentEntityType `json:"type,omitempty"`
	Id   string             `json:"id,omitempty"`
	Op   dirWatchOp         `json:"op"`
	// changes made while there were content errors are not limited to a single entry,
	// so it takes a full reload to show them
	Reload bool `json:"reload,omitempty"`
}

type processorOutputHandler func(outputFilePath string, data []byte) bool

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
}

type dirWatchHandler func(dwEvent dirWatchEvent)

type deployOptions struct {
	source      string
	destination string
	exclude     []string
	deleteOnly  bool
}
