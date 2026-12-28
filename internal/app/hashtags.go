package app

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// hashtagExtension makes hashtags a part of the markdown syntax:
// only the markdown parser can tell them from a `#` in a link, a code block, or the frontmatter.
type hashtagExtension struct{}

func (hashtagExtension) Extend(md goldmark.Markdown) {
	md.Parser().AddOptions(
		parser.WithInlineParsers(util.Prioritized(hashtagParser{}, 500)),
		parser.WithASTTransformers(util.Prioritized(hashtagTransformer{}, 500)),
	)
}

var hashtagNodeKind = ast.NewNodeKind("Hashtag")

// hashtagNode is a placeholder that hashtagTransformer replaces:
// whether a hashtag is inside a link only turns out once the text that follows it is parsed.
type hashtagNode struct {
	ast.BaseInline
	tag string
}

func (n *hashtagNode) Kind() ast.NodeKind {
	return hashtagNodeKind
}

func (n *hashtagNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"tag": n.tag}, nil)
}

type hashtagParser struct{}

func (hashtagParser) Trigger() []byte {
	return []byte{'#'}
}

func (hashtagParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, segment := block.PeekLine()
	hashtag := hashTagRegex.Find(line)
	if hashtag == nil || isPartOfAddressOrEntity(block.Source()[:segment.Start], line) {
		return nil
	}
	block.Advance(len(hashtag))
	node := &hashtagNode{tag: string(hashtag[1:])}
	node.AppendChild(node, ast.NewTextSegment(segment.WithStop(segment.Start+len(hashtag))))
	return node
}

type hashtagTransformer struct{}

func (hashtagTransformer) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	var hashtags []*hashtagNode
	err := ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if hashtag, ok := node.(*hashtagNode); ok && entering {
			hashtags = append(hashtags, hashtag)
		}
		return ast.WalkContinue, nil
	})
	check(err)
	for _, hashtag := range hashtags {
		label := hashtag.FirstChild()
		replacement := label
		if !isInsideLink(hashtag) {
			link := ast.NewLink()
			link.Destination = []byte("/" + deployTagsDirName + "/" + normalizeURIString(hashtag.tag) + "/")
			link.AppendChild(link, label)
			replacement = link
		}
		parent := hashtag.Parent()
		parent.ReplaceChild(parent, hashtag, replacement)
	}
}

func isPartOfAddressOrEntity(before []byte, hash []byte) bool {
	word := before[bytes.LastIndexAny(before, " \t\r\n()[]<>")+1:]
	// not every address is recognized as a link (e.g. a quoted one)
	return bytes.Contains(word, []byte("://")) ||
		bytes.HasSuffix(word, []byte("&")) && numericEntityRegexp.Match(hash)
}

func isInsideLink(node ast.Node) bool {
	for parent := node.Parent(); parent != nil; parent = parent.Parent() {
		if kind := parent.Kind(); kind == ast.KindLink || kind == ast.KindImage {
			return true
		}
	}
	return false
}
