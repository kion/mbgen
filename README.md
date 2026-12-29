# mbgen

An easy-to-use, intuitive and fast static **m**icro-**b**log site **gen**erator,
embracing the convention-over-configuration philosophy.

## Features

* Built-in admin (content management) interface
* Watch & hot reload mode: monitor changes to the content and media (image/video) files,
  generate the corresponding output files on the fly, and dynamically update the live view in browser
* Drafts: write and preview pages/posts locally, among the published ones, without deploying them
* Built-in search engine
* Archive Index generation
* Tag Index (Tag Cloud) generation
* Collections: group posts around the collection items they reference (e.g. books, board games, etc.)
  with auto-generated shelf-style collection pages and per-item post listings
* Feed generation with support for RSS 2.0, Atom, and JSON Feed formats
* Built-in support for pagination, as well as tag-based and date-based filtering
* Simple and intuitive media (image/video) embedding with custom rendering options
* Support for original image file resizing and thumbnail generation
* Easy to use content directives (e.g. hashtags, links to other posts/pages, etc.)
* Support for custom styling and includes
* Customizable configuration (pagination, thumbnails, etc.)
* Built-in support for deploying the generated site to a remote server using `rsync`

## Demo

My personal website - [kion.name](https://kion.name/) -
is generated using mbgen with the default theme.

## Installation

If you have Go installed:

```sh
go install github.com/kion/mbgen/v2/cmd/mbgen@latest
```

Otherwise, download the [latest binary release](https://github.com/kion/mbgen/releases/latest) for your OS,
rename it to `mbgen`, make it executable (`chmod +x mbgen` on any Unix-like system),
and either add it to your `PATH` to make the `mbgen` command available globally
or just place it in any dir to limit its usage from that dir only.

## Quick Start

Create an empty working dir for your site
and run the following command inside it:

```shell
$ mbgen init
```

This creates the following working dir structure:

```
├── config.yml ☜ sample config file
│   ├── deploy ☜ dir to be deployed to server
│   │   ├── favicon.ico ☜ sample favicon
│   │   ├── media ☜ media content dir
│   │   │   ├── page
│   │   │   │   ├── sample-page
│   │   │   ├── post
│   │   │   │   ├── sample-post-1
│   │   │   │   ├── ...
│   ├── include ☜ include files dir
│   │   ├── pretty-dark ☜ default theme include files dir
│   ├── pages ☜ page content markdown files dir
│   │   ├── sample-page.md
│   ├── posts ☜ post content markdown files dir
│   │   ├── sample-post-1.md
│   │   ├── ...
│   ├── themes ☜ themes dir
│   │   ├── pretty-dark ☜ default theme dir
```

Run the following command to generate your site:

```shell
$ mbgen generate
```

This generates all the static content files (`.html`) inside the `deploy` dir,
copies all the required theme resources (like fonts, styles, etc.) the static files require,
as well as generates the thumbnails for the content images whenever appropriate
_(this default behavior can be disabled in the `config.yml`)_.

Any previously generated files that no longer have a source
(e.g. the page of a deleted post, the thumbnails of a deleted image,
or the search files after disabling the search) are deleted.
The images/videos of a deleted page / post are not: see _content errors_ below.

Run the following command to start a simple http server to serve the generated site locally:

```shell
$ mbgen serve
```

Then open the following address in a browser to preview your site:

[http://localhost:8888/](http://localhost:8888/)

_(the default host and port values can be modified in the `config.yml`)_

## Admin Commands / Content Management

Use the `--admin` flag to render content management UI components to create/edit/delete pages and posts:

```shell
$ mbgen serve --admin
```

Alternatively, you can use the `--watch-reload` flag
to monitor any changes to the source content (`.md`) files in the `pages`, `posts`, and `drafts` dirs, and to the images / videos,
automatically regenerate the site on the fly, and see the changes dynamically reflected in browser.

```shell
$ mbgen serve --watch-reload
```

With either flag, the site is generated when the server starts, the same way the `generate` command does it.
With `--admin`, changes made to the content outside of the browser while it's running are generated as soon as you open a page.

If you delete the `.md` file of a page / post yourself, its media files are kept,
and you can review and clean them up right from the error bar shown in the browser.

Alternatively, use the following commands to create or delete a page / post, and to list all the existing ones:

```shell
$ mbgen create post <post-id>
$ mbgen create page <page-id>
$ mbgen delete post <post-id>
$ mbgen delete page <page-id>
$ mbgen list
```

`mbgen delete` deletes the media files as well, and generates the site.
It lists all the files and asks for a confirmation first, unless you use the `--yes` flag.
The home page, and pages / posts that others link to, can't be deleted: neither with this command, nor in the admin interface.

`mbgen list` prints nothing but the list, so that you can pipe it to other commands (e.g. `mbgen list | grep my-post`).
It supports the `--posts-only`, `--pages-only`, and `--drafts-only` flags.

## Drafts

Any page / post in the `pages` / `posts` dir goes live the next time you deploy the site.
If you want to keep one from being deployed, e.g. because it's not finished yet, make it a draft.

Drafts are stored in a separate dir, which has the same structure as the one for published content:

```
├── drafts
│   ├── media
│   │   ├── post
│   │   │   ├── my-idea
│   │   │   │   ├── img-1.jpg
│   ├── pages
│   ├── posts
│   │   ├── my-idea.md
```

* `mbgen generate` and `mbgen deploy` leave drafts out, along with their media files, tags, and collections.
  The only exception is the shared media directory: anything in there is always deployed.
* `mbgen serve --admin` and `mbgen serve --watch-reload` show drafts among the published content, marked with a crossed-out eye icon.
  While there are drafts, you can switch between three views at the top of the page:
    * **All**: everything, including drafts
    * **Published**: the whole site the way it would be deployed, i.e. without drafts
    * **Drafts**: a list of all the drafts

  None of them is selected while you're looking at a single draft: select one to get to the corresponding list.
* `mbgen serve` without any flags shows the site the way it was last generated, i.e. without drafts.
* `mbgen inspect` checks drafts as well, but content errors in drafts don't prevent the site from being generated.
* A published page / post can't link to a draft, since that would be a broken link on the live site. A draft can link to both published pages / posts and other drafts.
* An ID can only be used once, i.e. there can't be a draft and a published post with the same ID.

To create a draft, tick the checkbox in the **Create New Post** / **Create New Page** dialog, or use the `--draft` flag:

```shell
$ mbgen create post my-idea --draft
```

To publish it, or to turn a published page / post into a draft, click its eye icon (crossed out for drafts), or use the following commands:

```shell
$ mbgen publish post my-idea
$ mbgen unpublish post my-idea
```

Both generate the site as well, but neither deploys it:
an unpublished page / post stays on the live site until you run `mbgen deploy`.

You can change the ID of a draft when publishing it. This also updates all the links to it:

```shell
$ mbgen publish post my-idea my-trip
```

You can also move the files yourself. In this case, make sure to move both the `.md` file and the media dir:
it's a content error (see below) if only one of them is moved.

_If your site is in a public Git repository, and your drafts are meant to stay private, add the `drafts` dir to `.gitignore`._

## Deployment

If you have `rsync` installed and available in your `PATH`, use the built-in `deploy` command
to upload the site to a remote server
(which should be accessible via SSH and have `rsync` installed/available as well):

```shell
$ mbgen deploy
```

This is the recommended way: it always runs `generate` first, so the uploaded site is never outdated,
and nothing is uploaded if there are any content errors (e.g. media files of a deleted post that would stay public).

Alternatively, you can upload the `deploy` dir manually / using any tool of your choice.
In this case, make sure to run `mbgen generate` first, and to only upload the site if there are no errors.

Ideally, the sub-dirs and files inside the `deploy` dir should be uploaded in the following order:

* `media` dir - all the media files (images/videos)
* `page` dir - all the generated single page files
* `post` dir - all the generated single post files
* `posts` dir - all the generated paginated post files
* `tags` dir - all the generated tag-scoped post files
* `collections` dir - all the generated collection index, shelf, and item-scoped post files
* `archive` dir - all the generated archive index & month-scoped post files
* everything else inside the `deploy` dir, excluding the directories listed above

Anything that no longer exists in the `deploy` dir should only be deleted from the server after that.

This way you can avoid broken links/refs on the site during the upload process.

The built-in `deploy` command takes care of all that.
The `rsync` tool itself is invoked with the following options to upload the files:

```
--archive --compress --no-t --no-o --no-g --no-p --progress --verbose --force
```

and then with the following options to delete everything that no longer exists in the `deploy` dir from the server,
which makes it an exact copy of the `deploy` dir:

```
--archive --compress --no-t --no-o --no-g --no-p --progress --verbose --delete --existing --ignore-existing
```

_(it would upload only the files changed since the last deployment, which is what this tool is designed for! ;))_

In order to use the `mbgen deploy` command, the `deployPath`, `deployHost`, and `deployUsername` config options must be set in the `config.yml` file
(see more details in the corresponding section down below).

## Other Commands

* Inspect content directories and report/fix any issues found:

```shell
$ mbgen inspect
$ mbgen inspect --fix
```

* Delete generated files that are not needed anymore, or the media files of pages / posts that no longer exist
  (use the `--dry-run` flag to only list the files that would be deleted):

```shell
$ mbgen cleanup
$ mbgen cleanup media
```

* Parse content directories and print out the corresponding stats:
```shell
$ mbgen stats
```

* Install/update and/or activate a theme:
```shell
$ mbgen theme <action> <theme>
```

* Print out help/usage information:
```shell
$ mbgen help [command]
```

## General Conventions

* Content files should be placed inside the
  `pages` and `posts` dirs and have the `.md` file extension
  (any other files, as well as hidden ones, are ignored);
  see _Drafts_ above for the ones that should not be deployed
* The `deploy` dir contains all the content
  (images/videos, static resources, generated static `.html` site pages, etc.)
  to be uploaded to the web hosting server
* All the images/videos are stored inside the `deploy/media` dir
  and should be placed into the sub-dirs with names matching
  the names of the corresponding content files, e.g.:
  * Media files that are referenced from multiple posts or pages can be placed in `deploy/media/shared`
    to avoid duplication — this is the **shared media** directory
    * Shared media files can be referenced from any post or page using explicit file name directives
      (e.g. `{media:shared-1.jpg}` or `{with-media:shared-1.jpg}`), or patterns (e.g. `{media:shared-*}`)
    * Media resolution logic first looks for the file in the post/page specific directory (`deploy/media/<type>/<id>`);
      if not found there, it falls back to `deploy/media/shared` directory
      (this goes for patterns as well: shared files are only used if none of the post/page specific ones match)
    * The implicit `{media}`/`{with-media}` directives (without file arguments) **never** list files from the shared media directory
      (or from any sub-directories, e.g. `deploy/media/post/<id>/originals`: these files are uploaded along with the site,
      but only shown if referenced by name, e.g. `{media:originals/1.jpg}`)
    * A file that belongs to another post or page can't be used by its address (e.g. `![](/media/post/another-post/1.jpg)`):
      this is a content error (see below), since the file may be gone as soon as that post or page is deleted
  ```
  ├── deploy
  │   ├── media
  │   │   ├── page
  │   │   │   ├── sample-page
  │   │   │   │   ├── img-1.jpg
  │   │   │   │   ├── vid-1.mp4
  │   │   ├── post
  │   │   │   ├── sample-post-1
  │   │   │   │   ├── img-1.jpg
  │   │   │   │   ├── img-2.jpg
  │   │   │   │   ├── vid-1.mp4
  │   │   │   ├── sample-post-2
  │   │   │   │   ├── cover.png
  │   │   ├── shared
  │   │   │   ├── shared-1.jpg
  ├── pages
  │   ├── sample-page.md
  ├── posts
  │   ├── sample-post-1.md
  │   ├── sample-post-2.md
  ```
* Content files are a combination of the content body in the Markdown format
  along with Yaml formatted metadata in the beginning of the file
  * The name of a content file (without the `.md` extension) is the ID of the page / post;
    an ID can consist of letters (`a`-`z`, `A`-`Z`), digits, hyphens (`-`), and underscores (`_`)
  * A post's tag list is exclusively controlled by the YAML metadata `tags` section —
    tag link directives in the body (`#<tag>`, `{%tag%}`, `{%tag:<tag>%}`) render links only
    and do **not** affect the tag list
  * Tag titles are rendered as-is (preserving the original letter case and whitespace from the YAML `tags` section),
    while the corresponding tag page URIs are automatically normalized
    (non-alphanumeric characters replaced with `-`, surrounding separators trimmed, lowercased) —
    e.g. `Multi Word Tag` renders as `Multi Word Tag` in tag links, but points to `/tags/multi-word-tag/`
  * A post can also reference items of one or more **collections** via the YAML metadata `collections` section —
    a map of collection name to an ordered list of items, where each item is either a bare item name
    or a `name: image(s)` entry (with a single image file name or a list of image file names):
    ```
    collections:
      Board Games:
        - Game 1: [game1-cover1.jpg, game1-cover2.jpg]
        - Game 2: game2-cover.jpg
        - Game 3
      Books:
        - Some Book: book-cover.jpg
    ```
    * item images are resolved the same way as all other post media —
      the post media dir (`deploy/media/post/<post-id>/`) is checked first,
      with a fallback to the shared media dir (`deploy/media/shared/`)
      — and then, additionally, in the media dirs of the other posts referencing the same item
      (in the order of the posts, see below),
      so a post can list images that belong to related posts without moving them to the shared media dir;
      file extensions are optional (e.g. `game2-cover` resolves `game2-cover.*`),
      and patterns can be used as well (e.g. `game1-*`, or `"*-cover"`: YAML requires quotes if it starts with `*`)
    * an item does not have to be associated with an image in every referencing post (or at all) —
      all the images for a given item are aggregated across all the posts referencing it
      (deduplicated, in the order of the posts, which is defined by
      the `sortPostsBy` and `sortPostsOrder` config options,
      with the image order within a single post preserved as written),
      and up to 3 of them are rendered within a single composite image container
      on the corresponding collection page (items without any image get a placeholder container);
      to control the image order explicitly, list all the item images
      in the referencing post that comes first in that order
    * collection and item titles are rendered as-is, while the corresponding page URIs
      are automatically normalized the same way as tag URIs
    * the `generate` command then generates:
      * a collection page for each referenced collection (a shelf-style item grid,
        with each item linking to the corresponding item page;
        items are ordered by first appearance, i.e. in the same order as the posts referencing them),
        available under `/collections/<collection-uri>/`
      * a paginated list of the referencing posts for each collection item
        (structured the same way as tag pages), available under `/collections/<collection-uri>/<item-uri>/`
      * a collection index page listing all the collections (see the `generateCollectionIndex` config option),
        available under `/collections/`
    * each post referencing collection items also renders the corresponding collection/item links in its footer
      (an item link is only rendered when the item is referenced by more than one post —
      for single-post items the collection link only is rendered instead)
  * A collection can also be embedded within any **page**
    (pages only — using it in a post produces a warning and renders nothing)
    via the `{collection:...}` content directive,
    which renders the same collection view (title header + items section) inline
    (might be used to group collections and/or decorate them with additional text, media, etc.)
    * collection can be referenced either by its title or by its normalized URI
      — `{collection: Board Games}` and `{collection:board-games}` are equivalent
    * referencing an unknown collection produces a warning and renders nothing
    * default/standalone collection page is still generated
      even when the corresponding collection is embedded within one or more pages
  * A page that embeds collections via `{collection:...}` directives can additionally define a **meta collection**
    — a named grouping for ALL the collections it embeds — via the `meta-collection` metadata property:
    ```
    ---
    title: Travel Destinations
    meta-collection: Travel Destinations
    ---

    Intro text.

    {collection: Grand Landscapes}
    {collection: Cities}
    ```
    * meta collections produce no generated artifacts of their own —
      their only purpose is to be referenceable from posts
      via the `meta-collections` metadata property:
      ```
      meta-collections:
        - Travel Destinations
      ```
      (post footer then renders the meta collection title linking to the defining page)
    * each meta collection title MUST be unique across pages and must not collide with a regular collection URI
      — violations fail the `generate` command with an error (no files are written until fixed);
      referencing an unknown meta collection from a post produces a (non-fatal) warning
  * Post content file example:
    ```
    ---
    date: 2023-08-01
    time: 19:15
    title: Post title
    tags:
      - Tag1
      - Tag2
      - Multi Word Tag
    ---

    Post body in the markdown format

    * [Link to another post]({%post:sample-post-1%})
    * [Link to another page]({%page:sample-page%})

    #Tag4 #Tag5

    {media}
    ```
  * Page content file example:
    ```
    ---
    title: Page title
    ---

    Page body in the markdown format

    #Tag1 #Tag2

    {embed:youtu.be/A_bCdEfGhIj-X}
    ```
  * The following content directives are supported:
    * `{%<entry-type>:<entry-id>%}` — renders a URI to the given `<entry-id>` of the given `<entry-type>`, e.g.:
      * `[Sample Page]({%page:sample-page%})` — would render a link with title `Sample Page` to the page defined in the `pages/sample-page.md`
      * `[Sample Post 1]({%post:sample-post-1%})` — would render a link with title `Sample Post 1` to the post defined in the `posts/sample-post-1.md`
      * a link to a page / post that doesn't exist is a content error (see below), no matter how it's written, e.g. also `[Sample Post 1](/post/sample-post-1.html)`;
        a page / post can't be deleted while others link to it, and the admin interface shows links to these
    * `#<tag>` — renders a hashtag link to the corresponding tag page
      * links to a tag / collection page are only rendered if there is a post with that tag / collection
        (i.e. listed in its YAML metadata), otherwise the link text is rendered as plain text,
        since there is no such page; this goes for every way to write such a link in a page / post
      * a `#` inside a link or code is left as is; to keep any other one from becoming a hashtag link, write it as `\#`
      * if you need to render custom / multi-word link text, use one of the following alternatives:
        * `{%tag%}` (used as a Markdown link URL) — renders a URI to the tag page, auto-deriving the tag from the link text, e.g.:
          * `[Multi Word Tag]({%tag%})` — renders a link to `/tags/multi-word-tag/` with `Multi Word Tag` as link text
          * The tag URI is auto-derived from the link text using the same normalization rules (non-alphanumeric characters replaced with `-`, surrounding separators trimmed, lowercased)
        * `{%tag:<tag>%}` — renders a URI to the tag page for the given `<tag>`, e.g.:
          * `[My Custom Text]({%tag:multi-word-tag%})` — renders a link to `/tags/multi-word-tag/` with `My Custom Text` as link text
          * `[My Custom Text]({%tag:Multi Word Tag%})` — also renders a link to `/tags/multi-word-tag/` (spaces normalized)
          * `<tag>` supports alphanumeric characters, hyphens (`-`), and spaces
      * _note: tag content directives are purely a link rendering convenience — they do **not** add tags to the post's tag list;
        to have a tag appear on the post's tag list, it must be explicitly listed in the YAML metadata `tags` section_
    * `{%search:<search query>%}` — renders a URI to the search page with the given `<search query>`
      (_note: this content directive would work as expected only if
      the `enableSearch` configuration option was not disabled - see more details in the corresponding section below)_, e.g.:
      * `[Search for "something interesting"]({%search:something interesting%})` — would render a link with title `Search for "something interesting"` pointing to `/search.html?q=something%20interesting`
        * _Search would return content entries containing the words `something` **or** `interesting`_
      * `[Search for "something+interesting"]({%search:something+interesting%})` — would render a link with title `Search for "something+interesting"` pointing to `/search.html?q=something%2Binteresting`
        * _Search would return content entries containing the words `something` **and** `interesting`_
    * `{media(<properties>):<file(s)>}` — renders images/videos from the corresponding `deploy/media/<entry-id>` dir
      * to render specific media files, list them explicitly (comma-separated), e.g.:
        * `{media:1.jpg}`
        * `{media:1.jpg,2.png}`
        * `{media:1.mp4,1.jpg,2.png}`
      * **file extensions are optional** — list just the base name and every file with that name
        and any supported extension (in lower or upper case) is rendered, in the order of the file names:
        * `{media:1,2}` renders `1.jpg` and `2.PNG`
          (if there were a `1.png` as well, it would be rendered too)
      * **patterns** render all the files with a matching name, in the order of the file names, e.g. to show the images of a post in groups:
        * `{media:g1*}` renders all the files with a name starting with `g1`, such as `g1-1.JPG` and `g1-2.jpg`
        * `{media:g1*,g2*}` renders the files matching either of the patterns
        * `*` stands for any number of characters, `?` for any single character,
          and `[12]` for a single character that is either `1` or `2`,
          e.g. with the files `1.jpg`, `2.jpg`, and `12.jpg`:
          * `{media:[12]}` renders `1.jpg` and `2.jpg`
          * `{media:1*}` renders `1.jpg` and `12.jpg`
        * the extension is optional: `{media:*-1}` renders both `g1-1.JPG` and `g2-1.png`;
          if there is one, it has to be written exactly as in the file name: `{media:*.jpg}` doesn't render `g1-1.JPG`
        * a file that matches a pattern is only rendered once per directive, in the first place it is listed:
          `{media:g1-2,g1*}` renders `g1-2.jpg`, and then the other `g1*` files
        * files in sub-directories are only matched if the directory is a part of the pattern, e.g. `{media:originals/*}`
      * `{media}` (without any explicitly listed files)
        renders all the media files from the corresponding `deploy/media/<entry-id>` dir,
        in the order of the file names, _excluding the explicitly listed media files_
      * **the order** of the images and videos is the one they are listed in. With `{media}` and patterns, it's up to the file names,
        which are compared as text: `10.jpg` comes before `2.jpg`, so with 10 or more files use `01.jpg`, `02.jpg`, … `10.jpg`
      * **captions** are an optional, `|`-separated list appended after the file list:
        * targeted — `<name>: <caption>` attaches a caption to a specific file; the `<name>` may be
          given with or without an extension (a bare base name applies the caption to every file
          sharing that name), or as a pattern (applies the caption to every file matching it):
          * `{media:1,2,3 | 2: Second image | 3: Third image}`
          * `{media | 3: Third image}` (all media, caption only on `3.*`)
          * `{media:g1*,g2* | g1*: First group | g2-1: First image of the second group}`
          * a caption for a file name is preferred over the one for a pattern, and a longer pattern over a shorter one
        * nameless — a bare `<caption>` attaches to the directive's **single** file (so you don't
          have to repeat the file name); valid only when exactly one file or pattern is listed
          (with a pattern, every file matching it gets the caption):
          * `{media:1.jpg|Just one image}`
          * `{media:g1*|Same caption for each image}`
        * captions are rendered as plain text — Markdown is **not** parsed inside them
        * `:` separates the name from the caption; use `::` to include a literal `:` in a caption
          (e.g. `{media:1.jpg|Aspect 2::1}` renders the caption `Aspect 2:1`)
        * captions must **not** contain `|`, `{`, or `}` (these remain reserved delimiters)
        * a trailing/empty/dangling `|`, or a nameless caption with zero or several files listed,
          is ambiguous and is reported as a warning (see _content directive warnings_ below)
        * the caption rendering (position, styling) is theme-specific
          * see the corresponding theme documentation for details
      * additional properties might be supported by each specific theme to fine-tune the media container rendering
        * properties should be comma-separated and use `=`
          to separate the key (on the left) and the value (on the right) of each particular property:
          * `{media(key1=val1):1.jpg}`
          * `{media(key1=val1,key2=val2)}`
     * `{with-media(<properties>):<file(s)>} <related-content> {/}` -
       renders images/videos alongside the `<related-content>`
       * otherwise, works the same way as the `{media}` directive above (including optional
         extensions, patterns, and the `|`-separated caption list), e.g.:
         * `{with-media:1.jpg} ... {/}`
         * `{with-media:1.jpg,1.mp4} ... {/}`
         * `{with-media:g1*} ... {/}`
         * `{with-media:1,2 | 1: Video caption | 2: Image caption} ... {/}`
         * `{with-media:1.jpg|Single caption} ... {/}`
         * `{with-media} ... {/}`
    * `{embed:<url>}` — allows to embed media from the supported media content hosting platforms, e.g.:
      * `{embed:youtu.be/A_bCdEfGhIj-X}`
      * `{embed:vimeo.com/1234567890}`
      * The following platforms are currently supported:
        * YouTube
        * Vimeo
    * _content directive warnings_ — the `generate` and `inspect` commands report content directive
      problems so they can be fixed (the list is printed at the end of the `generate` output):
      * **malformed/ambiguous media captions** - e.g. a nameless caption with zero or several files
        listed, a dangling/trailing `|`, or a caption spec missing its `name:`
      * **missing media files** — a pattern, or a file name without an extension, that doesn't match any file
        (a missing file that is listed with its extension is a content error, see below)
      * **captions without a file** — a caption for a name or pattern that matches none of the files of its directive,
        e.g. `{media:g1* | g2-1: Text}`
      * **unparsed directives** — any leftover `{...}` directive that no handler recognized
        (typically a typo / invalid directive); `{...}` inside code (single/triple
        backticks) is ignored
      * each warning lists the source Markdown file and the offending directive
    * _content errors_ — mistakes that prevent the site from being generated:
      * a content file name with characters that are not allowed in an ID
      * a link to a page / post that doesn't exist, or to a draft
        * this goes for any kind of link to a page / post, e.g. `{%post:my-idea%}`, `/post/my-idea.html`, `../post/my-idea.html`,
          or the full address with either `http` or `https`
        * links to drafts are also looked for in the `include` files (e.g. a menu), except for the ones that are commented out
      * two pages / posts with the same ID, one of them being a draft
      * files of a draft in the `deploy` dir, or files of a published page / post in the `drafts` dir
      * an image or any other media file that belongs to another page / post (see the shared media directory above)
      * orphaned media files, i.e. the ones in `deploy/media/<type>/<id>` without a page / post with that ID,
        e.g. because it was deleted or renamed: they would be uploaded along with the site
        (run `mbgen cleanup media` to clean them up, or `mbgen cleanup media --dry-run` to only list them)
      * invalid `date`/`time`, or a missing `date` when it's required for feed generation (drafts only need it once they get published)
      * `tags` that is not a list, or a tag that YAML doesn't read as text (e.g. `yes` — wrap it in quotes)
      * content directive property without a value (e.g. `{media(x):1.jpg}`)
      * a media file that doesn't exist, but is listed with its extension in a content directive (e.g. `{media:1.jpg}`),
        also if only the case of the extension is different (e.g. the file is `1.JPG`)
      * meta collection conflicts, or a `homePage` that doesn't exist
      * the `generate` command lists all the errors along with the corresponding files,
        and doesn't generate anything until these are fixed
      * when running `mbgen serve` with the `--admin` or `--watch-reload` flag,
        the errors are displayed in the browser (with links to the pages / posts that need to be fixed)
        as well as in the terminal, and until they are fixed:
        * a page / post with an error is served in its last good version, and a new or renamed one is left out;
          all the others are up to date
        * nothing is updated if there is no last good version to serve (e.g. after a restart),
          if that version has an error by now (e.g. a link to a post that was deleted since),
          or if the error is not in a single page / post (e.g. a `homePage` that doesn't exist, or a menu that links to a draft)
        * orphaned media files don't hold anything up: they are listed in a separate error bar,
          which lets you review and clean them up
  * Custom/additional resources can be integrated on the global and/or theme level
    by placing a `head.html` file inside the `include` dir (for global level includes)
    and/or the `include/<theme-name>` dir (for theme level includes)
    * `head.html` can include any number of `<meta>`, `<link>`, `<script>` tags
      (as well as any other tags allowed in the `<head>` section of the HTML document)
      referencing additional resources (e.g. css/js files)
      * the actual additional resource files could simply be placed in the `deploy/res` dir
        and then referenced from the `head.html` file as follows:
        * `<link rel="stylesheet" href="/res/css/custom.css">`
        * `<script src="/res/js/custom.js"></script>`
      * _do **not** place your custom resources in the `deploy/resources` dir,
        as it's reserved for the theme-specific/generated resources/includes_
    * to include/reference additional resources for _pages_ only
      (i.e. these would never be included for _posts_), use the following include files:
      * `page-head.html` - is included in **all** generated page files
      * `page-head--<page>.html` - is included in the generated file for the **specific page only**
        (`<page>` is the name of the corresponding markdown content file without the `.md` extension,
        e.g. `page-head--sample-page.html`)
    * _global includes are injected before any theme-specific ones
      (i.e. theme-specific definitions override the global ones)_
    * each specific theme might also support some additional includes
      * sample files for the supported includes are automatically copied to the `include/<theme-name>` dir
        and should be modified/tweaked to include any custom markup and content

## Theme Specific Conventions

* [pretty-dark](https://github.com/kion/mbgen/blob/main/themes/pretty-dark/README.md) - the default theme

## Configuration

A number of configuration options can be specified in the `config.yml`
to customize the app behavior / generated output
(the options marked as **[required]** must be present and have a value defined,
while the [optional] ones do not require a value to be defined
or can even be completely omitted from the config):

* **[required]** `theme` - path to the active theme dir
  (either relevant to the working dir or an absolute one)
* **[required/optional]** `siteBaseURL` - the base URL of the site
  - must be specified if feed generation is enabled (see the `generateFeeds` option), optional otherwise
  - should include the protocol (either `http://` or `https://`)
  - the trailing slash (`/`) is allowed, but **not** needed
  - e.g. `https://kion.name`
* [optional] `siteName` - the name of the site
  - if `:` needs to be used in the site name,
    the property value must be enclosed in double quotes
  - this value is used in the generated feed files (if feed generation is enabled)
* [optional] `siteDescription` - the description of the site
  - if `:` needs to be used in the site description,
    the property value must be enclosed in double quotes
  - this value is used in the generated feed files (if feed generation is enabled)
* [optional] `homePage` - an id of the page to use as the site's home page
  - for example, if there was a `pages/sample-page.md` content file,
    it would be possible to set the value to `sample-page`
  - links to this page (e.g. `{%page:sample-page%}`) lead to the home page
* [optional] `generateArchive` - the posts archive generation is enabled by default,
  unless this setting is set to `no`
  - `generate` command generates an archive index page,
    as well as pages with posts for all the relevant year/month combinations
    (retrieved from the `date` property of each corresponding post content `.md` file) -
    the generated index page lists all the year/month combinations (along with the corresponding post counts)
    with links to the corresponding content pages
  - the generated archive index page is available under `/archive/` URI
  - set this setting to `no` to disable archive generation
* [optional] `generateTagIndex` - the tag index generation is enabled by default,
  unless this setting is set to `no`
  - `generate` command generates a tag index page
    (note, that the pages with posts for each tag are generated always, even if tag index is not) -
    the generated tag index page lists all the tags (along with the corresponding post counts)
    with links to the corresponding content pages
  - the generated archive index page is available under `/tags/` URI
  - set this setting to `no` to disable archive generation
* [optional] `generateCollectionIndex` - the collection index generation is enabled by default,
  unless this setting is set to `no`
  - `generate` command generates a collection index page listing all the collections
    (along with the corresponding item counts) with links to the corresponding collection pages
    (note, that the individual collection and collection item pages are generated always, even if the collection index is not)
  - the generated collection index page is available under `/collections/` URI
  - set this setting to `no` to disable collection index generation
* [optional] `generateFeeds` - the feed generation is disabled by default,
  unless this setting is set to a comma-separated list of feed formats to generate:
    * `rss` - RSS 2.0 feed
    * `atom` - Atom feed
    * `json` - JSON Feed
  - e.g. to generate all three feed formats, set the value to `rss, atom, json`
  - `generate` command generates the following feed files 
    (and links them within the generated content pages) 
    under the `deploy` dir, depending on the specified formats:
    * `rss.xml` - RSS 2.0 feed
    * `atom.xml` - Atom feed
    * `feed.json` - JSON Feed
  - the files of the formats that are not specified are deleted
* [optional] `feedPostCnt` - controls the maximum number of posts included in generated feeds
  - if not specified, the default value of `20` is used
* [optional] `feedPostViewOnWebsiteLinkText` - controls the "view on website" link text appended to each post content in generated feeds
  - if not specified, the default value of `View on website ⮵` is used
* [optional] `enableSearch` - the built-in search functionality is enabled by default,
  unless this setting is set to `no`
  * `generate` command generates:
    * a search index file (`/search.json`),
      containing searchable text content for all the page and post content (`.md`) files
      (including the content body, as well as the `title` and the `tags` property values)
    * a search UI page, which is available under `/search.html` URI
  * _note: the search functionality requires JavaScript to be enabled in the browser_
* [optional] `pageSize` - controls the maximum number of posts
  on any page that renders a list of posts
  - if not specified, the default value of `10` is used
* [optional] `sortPostsBy` - defines what the posts are sorted by
  - `filename` - by the name of the content (`.md`) file (this is the default)
  - `datetime` - by the `date` and `time` from the YAML metadata of the post
    - a post without a `time` is treated as if it was posted at the very beginning of that day
    - the creation time of the content file is used for a post without a `date`
      (or the time of its last change, if the file system doesn't store the creation time);
      _note: the creation time changes when a file is copied, e.g. to another computer or by `git clone`,
      and some editors create a new file on every save_
    - posts with exactly the same date and time are sorted by file name
* [optional] `sortPostsOrder` - defines the order in which the posts are sorted
  - `desc` - descending, i.e. from the newest post to the oldest one when sorted by `datetime` (this is the default)
  - `asc` - ascending
  - applies to all the lists of posts, including the tag, archive, and collection item pages, as well as the search results,
    and to the items and their images on the collection pages
  - does not apply to the feeds, which always use the descending order:
    since they only contain a limited number of posts (see `feedPostCnt`), new posts would never show up otherwise
* [optional] `resizeOrigImages` - the original image resizing is disabled by default,
  unless this setting is set to `yes`
  - the original images with the width/height (whichever one is larger)
    exceeding the value specified in the `maxImgSize` option
    (whether it's the explicitly specified or the default one)
    are resized (preserving the original image aspect ratio):
    see `maxImgSize` below for when this happens
  - the resized images replace the original files,
    so make sure to keep a copy of the ones that might be needed in their full size
  - set this setting to `yes` to enable the original image resizing
* [optional] `maxImgSize` - defines the max size (in pixels) for the original images
  - if not specified, the default value of `1920` is used
  - the original images with the width/height (whichever one is larger)
    exceeding this value are resized to fit the specified width/height
    (while preserving the original image aspect ratio)
    if the `resizeOrigImages` option is enabled, and:
    - the `generate` or the `deploy` command is run, or the site is deployed via the admin interface
      (in this case all the original images are inspected/resized)
    - the `serve` command is started with the `--admin` or `--watch-reload` flag (all the original images as well)
    - the `inspect` command is run with the `--fix` flag (all the original images as well)
    - an original image is uploaded via the admin interface (see the `serve` command with the `--admin` flag)
    - an original image is added or replaced while the `serve` command is running with the `--watch-reload` flag
* [optional] `useThumbs` - the thumbnail behavior (to optimize the page size / load time)
  is enabled by default, unless this setting is set to `no`:
    - `generate` command generates a number of thumbnails
      (preserving the original image aspect ratio)
      with widths/heights (whichever one is larger)
      matching the values of the `thumbSizes` option
      for each image inside the `deploy/media` sub-dirs
      with the file size (**in MB**) larger than the `thumbThreshold` value
      (whether it's the explicitly specified or the default one)
    - the thumbnails are generated again if the original image is replaced (i.e. if its modification time is a different one)
    - all the `<img>` tags for the generated output (`.html` files)
      use the original image URL for the `href` attribute
      and the corresponding thumbnail URL for the `src` attribute
      as well as `srcset` attribute with all the URI and width values
      (if the option is disabled, both the `href` and the `src`
      attributes are set to point to the original image URL,
      while the `srcset` is not used at all)
    - the following image formats are supported:
      - JPEG (`.jpg` and `.jpeg` file extensions)
      - PNG (`.png` file extension)
    - set this setting to `no` to disable the thumbnail behavior (the existing thumbnails are deleted)
* [optional] `thumbSizes` - defines the set of size values for the generated thumbnails,
  where each value corresponds to either the width or the height of the generated thumbnail
  (depending on which one is larger for the original image)
  - if not specified, the default widths are used: `480, 960`
  - ignored if the `useThumbs` option is disabled
* [optional] `thumbThreshold` - defines the min file size of the original image **in MB**
  to trigger the corresponding thumbnail generation
  - if not specified, the default value of `0.5` (i.e. **0.5 MB**) is used
  - ignored if the `useThumbs` option is disabled
* [optional] `jpegQuality` - defines the quality of the generated JPEG thumbnails and original image replacements
  (the value should be in the range from `70` to `100`)
  - if not specified, the default value of `85` is used
  - has no effect if both the `maxImgSize` and the `useThumbs` options are disabled
* [optional] `pngCompressionLevel` - defines the compression level of the generated PNG thumbnails and original image replacements
  (the value should be one of the following: `DefaultCompression`, `NoCompression`, `BestSpeed`, `BestCompression`)
  - if not specified, the default value of `DefaultCompression` is used
  - has no effect if both the `maxImgSize` and the `useThumbs` options are disabled
* [optional] `serveHost` - host to use for `serve` command
  - if not specified, the default value of `localhost` is used
* [optional] `servePort` - port to use for `serve` command
  - if not specified, the default value of `8888` is used
* [optional] `deployPath` - deploy destination path (e.g. `/var/www/html`)
  - must be specified for the `deploy` command to work
  - _if `deployHost` and `deployUsername` config options are not specified,
    the `deployPath` is used as a local path - this is mostly useful for testing purposes only_
* [optional] `deployHost` - remote host (a domain name or an IP address) to deploy the site to
* [optional] `deployUsername` - username for the SSH connection to the remote deployment host

## Development

See [ARCHITECTURE.md](https://github.com/kion/mbgen/blob/main/ARCHITECTURE.md) for how mbgen works on the inside.

## License

Distributed under the GNU AGPLv3 license.

See [LICENSE](https://github.com/kion/mbgen/blob/main/LICENSE) for more information.
