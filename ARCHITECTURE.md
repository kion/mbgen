# System Architecture

How mbgen works on the inside, mostly in diagrams.
For how to use it, see the [README](README.md).

The most relevant files of the code are listed below each diagram.
All of them are in [`internal/app`](internal/app).

* [Overview](#overview)
* [Commands](#commands)
* [From Markdown to HTML](#from-markdown-to-html)
* [Generating the site](#generating-the-site)
* [Serving the site](#serving-the-site)
* [Admin mode](#admin-mode)
* [Watch / reload mode](#watch--reload-mode)
* [Drafts](#drafts)
* [Deployment](#deployment)

## Overview

* There is no database: everything is a file in the working dir.
* The `deploy` dir is exactly what gets uploaded, so the original images and videos are in there, too.

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/generated-files.svg" alt="Generated files" align="absmiddle"> <img src="docs/legend/in-memory-only.svg" alt="In memory only" align="absmiddle"> <img src="docs/legend/commands.svg" alt="Commands" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .edgeLabel i { color: #a5dbe5; background: #1d2329; border: 1px solid #6fb0bd; border-radius: 10px; padding: 1px 8px } .labelBkg:has(i), .edgeLabel:has(i), .edgeLabel p:has(i) { background: transparent } .label div { display: table !important; margin: 0 auto }"}}%%
flowchart LR
    subgraph content ["Content"]
        %% invisible, keeps the "Content" label away from the boxes
        subgraph spacer [" "]
            subgraph published ["Published"]
                markdown["<i>pages/</i>, <i>posts/</i><br/>Markdown"]:::yours
                media["<i>deploy/media/</i><br/>images, videos"]:::yours
            end
            subgraph drafts ["Drafts"]
                draftMarkdown["<i>drafts/pages/</i><br/><i>drafts/posts/</i><br/>Markdown"]:::yours
                draftMedia["<i>drafts/media/</i><br/>images, videos"]:::yours
            end
        end
    end
    subgraph design ["Design"]
        templates["<i>themes/…/templates/</i><br/>HTML templates"]:::yours
        include["<i>include/</i><br/>custom HTML"]:::yours
        resources["<i>themes/…/resources/</i><br/>CSS, fonts"]:::yours
    end
    subgraph mbgen ["mbgen"]
        parser["Parser"]:::step
        images["Image processing"]:::step
        renderer["Renderer"]:::step
        server["Web server"]:::step
    end
    deploy["<i>deploy/</i><br/>the site"]:::output
    preview["All pages,<br/>with the drafts"]:::memory
    browser(["Browser"]):::plain
    live(["Live site"]):::plain

    markdown --> parser
    draftMarkdown -.->|"&nbsp;&nbsp;<i>serve</i>&nbsp;&nbsp;"| parser
    media --> images
    draftMedia -.->|"&nbsp;&nbsp;<i>serve</i>&nbsp;&nbsp;"| images
    parser -->|"&nbsp;&nbsp;pages, posts&nbsp;&nbsp;"| renderer
    templates --> renderer
    include --> renderer
    renderer -->|"&nbsp;&nbsp;HTML, search index,&nbsp;&nbsp;<br/>&nbsp;&nbsp;feeds&nbsp;&nbsp;"| deploy
    images -->|"&nbsp;&nbsp;thumbnails&nbsp;&nbsp;"| deploy
    resources -->|"&nbsp;&nbsp;copied&nbsp;&nbsp;"| deploy
    renderer -.->|"&nbsp;&nbsp;<i>serve</i>&nbsp;&nbsp;"| preview
    deploy --> server
    preview -.-> server
    server --> browser
    deploy -->|"&nbsp;&nbsp;rsync&nbsp;&nbsp;"| live

    style spacer fill:none,stroke:none
    classDef plain fill:none,stroke:#8b929c
    classDef yours fill:#466b99,stroke:#a9bdd6,color:#f3f4f6
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef output fill:#397662,stroke:#9cc4b4,color:#f3f4f6
    classDef memory fill:#7a6020,stroke:#d3bd84,color:#f3f4f6,stroke-dasharray:5 3
```

* Dashed lines: only with `serve --admin` and `serve --watch-reload`.
* Thumbnails are saved next to the original image, so the ones of drafts stay in `drafts/media/`.
* Not shown: `config.yml`, which is read once at the start, and used by all the parts.

Code: [`parser.go`](internal/app/parser.go), [`imgutil.go`](internal/app/imgutil.go), [`processor.go`](internal/app/processor.go), [`tcutil.go`](internal/app/tcutil.go), [`netutil.go`](internal/app/netutil.go), [`deploy.go`](internal/app/deploy.go), [`config.go`](internal/app/config.go)

## Commands

Most of the work is done by two operations: _generating the site_ and _updating the served site_.

Legend: <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/commands.svg" alt="Commands" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .command i { color: #a5dbe5 } .command .label * { line-height: 9px !important; overflow: visible !important } .label div { display: table !important; margin: 0 auto }", "flowchart": {"wrappingWidth": 300}}}%%
flowchart LR
    generate(["<i>generate</i>"]):::command
    deployCmd(["<i>deploy</i>"]):::command
    publish(["<i>publish</i>, <i>unpublish</i>"]):::command
    delete(["<i>delete</i>"]):::command
    serveAdmin(["<i>serve --admin</i>"]):::command
    serveWatch(["<i>serve --watch-reload</i>"]):::command
    serve(["<i>serve</i>"]):::command
    create(["<i>create</i>"]):::command
    read(["<i>list</i>, <i>stats</i>, <i>inspect</i>"]):::command
    cleanup(["<i>cleanup</i>"]):::command
    setup(["<i>init</i>, <i>theme</i>"]):::command

    move["Move the files<br/>between drafts and published"]:::step
    remove["Delete the files<br/>of a page or post"]:::step
    full["Generate the site"]:::step
    upload["Upload <i>deploy/</i>"]:::step
    update["Update the served site<br/>at the start and on every change"]:::step
    show["Show <i>deploy/</i> as it is"]:::step
    file["Add a Markdown file"]:::step
    report["Read the content,<br/>print a report,<br/>or fix issues (<i>--fix</i>)"]:::step
    clean["Delete generated files,<br/>orphaned media files"]:::step
    install["Write <i>config.yml</i>,<br/>download samples, themes<br/>from GitHub"]:::step

    generate --> full
    deployCmd -->|"&nbsp;&nbsp;first&nbsp;&nbsp;"| full
    deployCmd -->|"&nbsp;&nbsp;then&nbsp;&nbsp;"| upload
    publish -->|"&nbsp;&nbsp;first&nbsp;&nbsp;"| move
    publish -->|"&nbsp;&nbsp;then&nbsp;&nbsp;"| full
    delete -->|"&nbsp;&nbsp;first&nbsp;&nbsp;"| remove
    delete -->|"&nbsp;&nbsp;then&nbsp;&nbsp;"| full
    serveAdmin --> update
    serveWatch --> update
    serve --> show
    create --> file
    read --> report
    cleanup --> clean
    setup --> install

    classDef command fill:#1d2329,stroke:#6fb0bd,color:#a5dbe5
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
```

`inspect --fix` changes files instead of printing a report:

* Resizes images that are too large.
* Renames pages and posts with invalid IDs, along with their media files, and updates the links to them.

Code: [`app.go`](internal/app/app.go), [`commands.go`](internal/app/commands.go), [`content_commands.go`](internal/app/content_commands.go)

## From Markdown to HTML

What a post or page goes through on its way to the site:

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/generated-files.svg" alt="Generated files" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .label div { display: table !important; margin: 0 auto } .tree .label * { text-align: left !important; line-height: 1.3 !important }", "flowchart": {"wrappingWidth": 300}}}%%
flowchart TB
    markdown["<i>pages/page-1.md</i><br/><i>posts/post-1.md</i>"]:::yours
    media["<i>deploy/media/page/page-1/</i><br/><i>deploy/media/post/post-1/</i>"]:::yours
    directives["<i>media.html</i><br/><i>content-….html</i><br/>templates of the directives"]:::yours
    parser["Parser<br/>frontmatter, directives, Markdown"]:::step
    post["<i>page.html</i>, <i>post.html</i><br/>template of a single page or post"]:::yours
    entry["Render the post or page"]:::step
    pager["<i>pager.html</i>"]:::yours
    list["Combine several posts"]:::step
    include["<i>include/</i><br/><i>head.html</i><br/><i>header.html</i>, …"]:::yours
    main["<i>main.html</i><br/>template around everything"]:::yours
    page["Render the complete page"]:::step
    single["<i>deploy</i><br/><i>├── page</i><br/><i>│&nbsp;&nbsp;&nbsp;├── page-1.html</i><br/><i>├── post</i><br/><i>│&nbsp;&nbsp;&nbsp;├── post-1.html</i>"]:::output
    lists["<i>deploy</i><br/><i>├── archive</i><br/><i>├── collections</i><br/><i>├── posts</i><br/><i>├── tags</i><br/><i>├── index.html</i>"]:::output
    text["<i>deploy</i><br/><i>├── atom.xml</i><br/><i>├── feed.json</i><br/><i>├── rss.xml</i><br/><i>├── search.json</i>"]:::output

    markdown --> parser
    media --> parser
    directives --> parser
    parser -->|"&nbsp;&nbsp;text, title,&nbsp;&nbsp;<br/>&nbsp;&nbsp;date, tags, …&nbsp;&nbsp;"| entry
    post --> entry
    entry --> page
    entry --> list
    pager --> list
    list --> page
    main --> page
    include --> page
    page --> single
    page --> lists
    parser -->|"&nbsp;&nbsp;without templates&nbsp;&nbsp;"| text

    class single,lists,text tree
    classDef yours fill:#466b99,stroke:#a9bdd6,color:#f3f4f6
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef output fill:#397662,stroke:#9cc4b4,color:#f3f4f6
```

* Lists and feeds only contain posts, while the search index contains pages as well.
* The archive, tag index, collection, and search pages have templates of their own, which go into `main.html` as well.

Code: [`parser.go`](internal/app/parser.go), [`hashtags.go`](internal/app/hashtags.go), [`post_order.go`](internal/app/post_order.go), [`collections.go`](internal/app/collections.go), [`list_page_links.go`](internal/app/list_page_links.go), [`processor.go`](internal/app/processor.go), [`tcutil.go`](internal/app/tcutil.go)

## Generating the site

Either the whole site is generated, or no page is changed at all: a single content error stops it
(e.g. a link to a post that doesn't exist).

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/generated-files.svg" alt="Generated files" align="absmiddle"> <img src="docs/legend/stopped-by-errors.svg" alt="Stopped by errors" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .label div { display: table !important; margin: 0 auto }"}}%%
flowchart TB
    originals["<i>deploy/media/</i><br/>images"]:::yours
    markdown["<i>pages/</i>, <i>posts/</i>"]:::yours
    resources["<i>themes/…/resources/</i>"]:::yours
    templates["<i>themes/…/templates/</i><br/><i>include/</i>"]:::yours

    resize["Resize images that are too large"]:::step
    parse["Parse pages and posts,<br/>generate missing thumbnails"]:::step
    check{"Content<br/>errors?"}:::plain
    stop["List all the errors.<br/>The pages stay as they are."]:::stop
    copy["Copy the theme resources"]:::step
    render["Render everything,<br/>only write what has changed"]:::step
    clean["Delete what is no longer needed,<br/>e.g. pages of deleted posts"]:::step
    report["Print statistics and warnings"]:::step
    deploy["<i>deploy/</i>"]:::output

    originals --> resize
    markdown --> parse
    resize --> parse
    parse --> check
    check -->|"&nbsp;&nbsp;yes&nbsp;&nbsp;"| stop
    check -->|"&nbsp;&nbsp;no&nbsp;&nbsp;"| copy
    resources --> copy
    copy --> render
    templates --> render
    render --> clean
    clean --> report
    copy --> deploy
    render --> deploy
    clean --> deploy

    classDef plain fill:none,stroke:#8b929c
    classDef yours fill:#466b99,stroke:#a9bdd6,color:#f3f4f6
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef output fill:#397662,stroke:#9cc4b4,color:#f3f4f6
    classDef stop fill:#7a352c,stroke:#d9a199,color:#f3f4f6
```

* When a Markdown file is deleted by hand, its images and videos are kept.
* These orphaned media files count as a content error until they are cleaned up.

Code: [`processor.go`](internal/app/processor.go), [`parser.go`](internal/app/parser.go), [`imgutil.go`](internal/app/imgutil.go), [`content_errors.go`](internal/app/content_errors.go), [`content_links.go`](internal/app/content_links.go), [`content_ids.go`](internal/app/content_ids.go), [`clean_up.go`](internal/app/clean_up.go)

## Serving the site

This is what `--admin` and `--watch-reload` have in common.
Unlike with `generate`, a content error must not stop the server, or hold up the changes in other posts.

**Updating the served site**

* Runs when the server starts (which also resizes images and copies the theme resources), and after every change.
* Only one update runs at a time.

Legend: <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/generated-files.svg" alt="Generated files" align="absmiddle"> <img src="docs/legend/in-memory-only.svg" alt="In memory only" align="absmiddle"> <img src="docs/legend/stopped-by-errors.svg" alt="Stopped by errors" align="absmiddle"> <img src="docs/legend/user-actions.svg" alt="User actions" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .label div { display: table !important; margin: 0 auto } .action .label * { line-height: 9px !important; overflow: visible !important }", "flowchart": {"wrappingWidth": 300}}}%%
flowchart TB
    change(["Start the server, or change the content"]):::action
    parse["Parse pages and posts,<br/>unchanged ones come from a cache"]:::step
    check{"Content<br/>errors?"}:::plain
    good["Use their last good version,<br/>leave out new ones"]:::step
    render["Render the<br/>published content"]:::step
    wait["Leave <i>deploy/</i> as it is"]:::stop
    deploy["<i>deploy/</i>"]:::output
    drafts["Render all pages again,<br/>with the drafts"]:::step
    preview["All pages,<br/>with the drafts"]:::memory

    change --> parse
    parse --> check
    check -->|"&nbsp;&nbsp;no&nbsp;&nbsp;"| render
    check -->|"&nbsp;&nbsp;yes, in some&nbsp;&nbsp;<br/>&nbsp;&nbsp;pages or posts&nbsp;&nbsp;"| good
    good --> render
    check -->|"&nbsp;&nbsp;yes, without a good&nbsp;&nbsp;<br/>&nbsp;&nbsp;version in memory, or&nbsp;&nbsp;<br/>&nbsp;&nbsp;for the whole site&nbsp;&nbsp;"| wait
    render --> deploy
    render --> drafts
    wait --> drafts
    drafts --> preview

    classDef plain fill:none,stroke:#8b929c
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef output fill:#397662,stroke:#9cc4b4,color:#f3f4f6
    classDef memory fill:#7a6020,stroke:#d3bd84,color:#f3f4f6,stroke-dasharray:5 3
    classDef stop fill:#7a352c,stroke:#d9a199,color:#f3f4f6
    classDef action fill:#1d2329,stroke:#b7cc7e,color:#d3e3a3
```

* The errors are shown in a bar in the browser.
* Without any drafts, the second render is skipped, and all pages come from `deploy/`.

Code: [`processor.go`](internal/app/processor.go), [`parser_cache.go`](internal/app/parser_cache.go), [`content_errors.go`](internal/app/content_errors.go), [`content_versions.go`](internal/app/content_versions.go), [`drafts.go`](internal/app/drafts.go), [`site.go`](internal/app/site.go)

**Opening a page**: where it comes from depends on the view selected in the browser.

Legend: <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/generated-files.svg" alt="Generated files" align="absmiddle"> <img src="docs/legend/in-memory-only.svg" alt="In memory only" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .label div { display: table !important; margin: 0 auto }"}}%%
flowchart LR
    browser(["Browser"]):::plain
    view{"Selected<br/>view?"}:::plain
    preview["All pages,<br/>with the drafts"]:::memory
    deploy["<i>deploy/</i>"]:::output
    scripts["Add the scripts<br/>of the current mode"]:::step

    browser -->|"&nbsp;&nbsp;opens a page&nbsp;&nbsp;"| view
    view -->|"&nbsp;&nbsp;All, Drafts&nbsp;&nbsp;"| preview
    view -->|"&nbsp;&nbsp;Published&nbsp;&nbsp;"| deploy
    preview --> scripts
    deploy --> scripts
    scripts -->|"&nbsp;&nbsp;HTML&nbsp;&nbsp;"| browser

    classDef plain fill:none,stroke:#8b929c
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef output fill:#397662,stroke:#9cc4b4,color:#f3f4f6
    classDef memory fill:#7a6020,stroke:#d3bd84,color:#f3f4f6,stroke-dasharray:5 3
```

The scripts are only added to the response, and never written to `deploy/`.

Code: [`netutil.go`](internal/app/netutil.go), [`site.go`](internal/app/site.go), [`inject-js/`](internal/app/inject-js/)

## Admin mode

`mbgen serve --admin`: content is changed in the browser. For example, editing a post:

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle">

```mermaid
%%{init: {"themeVariables": {"actorBkg": "transparent", "actorBorder": "#8b929c"}, "themeCSS": "rect[name=S] { fill: #494d54; stroke: #a3a7ae } rect[name=S] ~ text tspan { fill: #f3f4f6 } rect[name=F] { fill: #466b99; stroke: #a9bdd6 } rect[name=F] ~ text tspan { fill: #ffeea0 } rect[name=F] ~ text { font-family: monospace !important }"}}%%
sequenceDiagram
    participant B as Browser
    participant S as Web server
    participant F as posts/post-1.md

    B->>S: Open a page
    opt Files were changed outside of the browser
        S->>S: Update the served site
    end
    S-->>B: Page with the admin scripts
    B->>S: Edit
    S->>F: Read
    S-->>B: Markdown, shown in the editor
    B->>S: Save
    S->>F: Write
    S->>S: Update the served site
    alt The new version can be shown
        S-->>B: New HTML of the post, replaces the old one
    else It has content errors
        S-->>B: List of errors, the text is saved anyway
    end
```

Code: [`netutil.go`](internal/app/netutil.go), [`inject-js/admin.js`](internal/app/inject-js/admin.js)

The other actions follow the same pattern: check, change the files, update the served site.
The buttons do the same as these commands. Only media files don't have a command of their own.

Legend: <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/stopped-by-errors.svg" alt="Stopped by errors" align="absmiddle"> <img src="docs/legend/commands.svg" alt="Commands" align="absmiddle"> <img src="docs/legend/user-actions.svg" alt="User actions" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .command i { color: #a5dbe5 } .command .label *, .action .label * { line-height: 9px !important; overflow: visible !important } .label div { display: table !important; margin: 0 auto }", "flowchart": {"wrappingWidth": 300}}}%%
flowchart LR
    create(["<i>create</i>"]):::command
    delete(["<i>delete</i>"]):::command
    publish(["<i>publish</i>, <i>unpublish</i>"]):::command
    media(["Add or delete media files"]):::action
    deployBtn(["<i>deploy</i>"]):::command
    generate(["<i>generate</i>"]):::command

    checkCreate{"ID already taken,<br/>or content errors?"}:::plain
    checkDelete{"Others link to it, or<br/>it's the home page?"}:::plain
    checkPublish{"Content errors or<br/>broken links afterwards?"}:::plain
    checkDeploy{"Content<br/>errors?"}:::plain
    add["Add a Markdown file"]:::step
    remove["Delete all its files"]:::step
    move["Move all its files<br/>undone if anything fails"]:::step
    upload["Save the files,<br/>or delete them"]:::step
    refuse["Change nothing,<br/>show the reason"]:::stop
    update["Update the<br/>served site"]:::step
    uploadSite["Upload <i>deploy/</i>"]:::step
    uploadNothing["Upload nothing,<br/>list the errors"]:::stop

    create --> checkCreate
    checkCreate -->|"&nbsp;&nbsp;no&nbsp;&nbsp;"| add
    checkCreate -->|"&nbsp;&nbsp;yes&nbsp;&nbsp;"| refuse
    delete --> checkDelete
    checkDelete -->|"&nbsp;&nbsp;no&nbsp;&nbsp;"| remove
    checkDelete -->|"&nbsp;&nbsp;yes&nbsp;&nbsp;"| refuse
    publish --> checkPublish
    checkPublish -->|"&nbsp;&nbsp;no&nbsp;&nbsp;"| move
    checkPublish -->|"&nbsp;&nbsp;yes&nbsp;&nbsp;"| refuse
    media --> upload
    add --> update
    remove --> update
    move --> update
    upload --> update
    deployBtn --> generate
    generate --> checkDeploy
    checkDeploy -->|"&nbsp;&nbsp;no&nbsp;&nbsp;"| uploadSite
    checkDeploy -->|"&nbsp;&nbsp;yes&nbsp;&nbsp;"| uploadNothing

    classDef plain fill:none,stroke:#8b929c
    classDef command fill:#1d2329,stroke:#6fb0bd,color:#a5dbe5
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef stop fill:#7a352c,stroke:#d9a199,color:#f3f4f6
    classDef action fill:#1d2329,stroke:#b7cc7e,color:#d3e3a3
```

Code: [`netutil.go`](internal/app/netutil.go), [`content_management.go`](internal/app/content_management.go), [`content_files.go`](internal/app/content_files.go), [`deploy.go`](internal/app/deploy.go), [`inject-js/admin.js`](internal/app/inject-js/admin.js), [`inject-js/content-dialog.js`](internal/app/inject-js/content-dialog.js)

## Watch / reload mode

`mbgen serve --watch-reload`: content is changed in any editor, and the browser follows.

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle">

```mermaid
%%{init: {"themeVariables": {"actorBkg": "transparent", "actorBorder": "#8b929c"}, "themeCSS": "rect[name=S] { fill: #494d54; stroke: #a3a7ae } rect[name=S] ~ text tspan { fill: #f3f4f6 } rect[name=F] { fill: #466b99; stroke: #a9bdd6 } rect[name=F] ~ text tspan { fill: #ffeea0 } rect[name=F] ~ text { font-family: monospace !important }"}}%%
sequenceDiagram
    participant E as Editor
    participant F as posts/post-1.md
    participant S as mbgen
    participant B as Browser

    B->>S: Open a page
    S-->>B: Page with the reload script
    B->>S: Connect via WebSocket
    E->>F: Save
    F->>S: File system event
    Note over S: Wait 200 ms: many editors<br/>save a file in several steps
    S->>S: Update the served site
    S->>B: WebSocket message: the post was updated
    alt Only the post itself is affected
        B->>S: Request the post
        S-->>B: New HTML, replaces the old one
    else For example, a new post, or content errors
        B->>B: Reload the page
    end
```

Code: [`fsutil.go`](internal/app/fsutil.go), [`commands.go`](internal/app/commands.go), [`open_pages.go`](internal/app/open_pages.go), [`netutil.go`](internal/app/netutil.go), [`inject-js/watch-reload.js`](internal/app/inject-js/watch-reload.js)

Which changes are noticed, and what happens before the update:

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/user-actions.svg" alt="User actions" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .label div { display: table !important; margin: 0 auto } .action .label * { line-height: 9px !important; overflow: visible !important }"}}%%
flowchart LR
    markdown["<i>pages/</i>, <i>posts/</i><br/><i>drafts/pages/</i><br/><i>drafts/posts/</i>"]:::yours
    media["<i>deploy/media/</i><br/><i>drafts/media/</i><br/>images, videos"]:::yours
    other["<i>config.yml</i><br/><i>include/</i>, <i>themes/</i>"]:::yours
    renamed["Renamed: rename its media dir<br/>Deleted: delete its page"]:::step
    resize["New image: resize it<br/>if it's too large"]:::step
    update["Update the<br/>served site"]:::step
    notify["Notify all<br/>open pages"]:::step
    restart(["Restart the server"]):::action

    markdown --> renamed
    media --> resize
    renamed --> update
    resize --> update
    update --> notify
    other -.->|"&nbsp;&nbsp;not watched&nbsp;&nbsp;"| restart

    classDef yours fill:#466b99,stroke:#a9bdd6,color:#f3f4f6
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef action fill:#1d2329,stroke:#b7cc7e,color:#d3e3a3
```

A page that was open while the server was down is reloaded as soon as it's connected again.

Code: [`fsutil.go`](internal/app/fsutil.go), [`commands.go`](internal/app/commands.go), [`imgutil.go`](internal/app/imgutil.go)

## Drafts

Whether a page or post is a draft only depends on where its files are:

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/generated-files.svg" alt="Generated files" align="absmiddle"> <img src="docs/legend/commands.svg" alt="Commands" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .plain i { color: inherit } .edgeLabel i { color: #a5dbe5; background: #1d2329; border: 1px solid #6fb0bd; border-radius: 10px; padding: 1px 8px } .labelBkg:has(i), .edgeLabel:has(i), .edgeLabel p:has(i) { background: transparent } .label div { display: table !important; margin: 0 auto } .tree .label * { text-align: left !important; line-height: 1.3 !important }", "flowchart": {"wrappingWidth": 300}}}%%
flowchart LR
    draft["<b>Draft</b><br/><i>drafts</i><br/><i>├── media</i><br/><i>│&nbsp;&nbsp;&nbsp;├── page</i><br/><i>│&nbsp;&nbsp;&nbsp;│&nbsp;&nbsp;&nbsp;├── page-1</i><br/><i>│&nbsp;&nbsp;&nbsp;├── post</i><br/><i>│&nbsp;&nbsp;&nbsp;│&nbsp;&nbsp;&nbsp;├── post-1</i><br/><i>├── pages</i><br/><i>│&nbsp;&nbsp;&nbsp;├── page-1.md</i><br/><i>├── posts</i><br/><i>│&nbsp;&nbsp;&nbsp;├── post-1.md</i>"]:::yours
    published["<b>Published</b><br/><i>deploy</i><br/><i>├── media</i><br/><i>│&nbsp;&nbsp;&nbsp;├── page</i><br/><i>│&nbsp;&nbsp;&nbsp;│&nbsp;&nbsp;&nbsp;├── page-1</i><br/><i>│&nbsp;&nbsp;&nbsp;├── post</i><br/><i>│&nbsp;&nbsp;&nbsp;│&nbsp;&nbsp;&nbsp;├── post-1</i><br/><i>pages</i><br/><i>├── page-1.md</i><br/><i>posts</i><br/><i>├── post-1.md</i>"]:::yours
    generated["<b>Generated</b><br/><i>deploy</i><br/><i>├── page</i><br/><i>│&nbsp;&nbsp;&nbsp;├── page-1.html</i><br/><i>├── post</i><br/><i>│&nbsp;&nbsp;&nbsp;├── post-1.html</i>"]:::output
    live["<b>Live site</b><br/>exact copy of <i>deploy/</i>"]:::plain

    draft -->|"&nbsp;&nbsp;<i>publish</i>&nbsp;&nbsp;"| published
    published -->|"&nbsp;&nbsp;<i>unpublish</i>&nbsp;&nbsp;"| draft
    published -->|"&nbsp;&nbsp;<i>generate</i>&nbsp;&nbsp;"| generated
    generated -->|"&nbsp;&nbsp;<i>deploy</i>&nbsp;&nbsp;"| live

    class draft,published,generated tree
    classDef plain fill:none,stroke:#8b929c
    classDef yours fill:#466b99,stroke:#a9bdd6,color:#f3f4f6
    classDef output fill:#397662,stroke:#9cc4b4,color:#f3f4f6
```

* `publish`, `unpublish`, and `deploy` generate the site as well.
* Nothing of a draft is ever written to `deploy/`, so there is nothing to leave out when deploying.
* An unpublished page or post stays online until the next deployment.

Code: [`content_files.go`](internal/app/content_files.go), [`content_management.go`](internal/app/content_management.go), [`drafts.go`](internal/app/drafts.go)

## Deployment

* Images come first, and lists of posts after the posts, to avoid broken links during the upload.
* For the same reason, files are deleted last.

Legend: <img src="docs/legend/source-files.svg" alt="Source files" align="absmiddle"> <img src="docs/legend/what-mbgen-does.svg" alt="What mbgen does" align="absmiddle"> <img src="docs/legend/generated-files.svg" alt="Generated files" align="absmiddle"> <img src="docs/legend/stopped-by-errors.svg" alt="Stopped by errors" align="absmiddle">

```mermaid
%%{init: {"themeCSS": "i { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 0.875em; font-style: normal; color: #ffeea0 } .label div { display: table !important; margin: 0 auto } .cluster-label i { background: #494d54; border-radius: 4px; padding: 1px 6px }"}}%%
flowchart TB
    generate["Generate the site"]:::step
    check{"Content<br/>errors?"}:::plain
    stop["Nothing is uploaded"]:::stop
    upload["Upload with rsync"]:::step
    subgraph order ["Content of <i>deploy/</i>, in this order"]
        direction LR
        media["<i>media/</i>"]:::yours
        single["<i>page/</i>, <i>post/</i>"]:::output
        lists["<i>archive/</i>, <i>collections/</i>,<br/><i>posts/</i>, <i>tags/</i>"]:::output
        rest["everything<br/>else"]:::output
        remove["Delete what doesn't<br/>exist locally anymore"]:::step
        media --> single --> lists --> rest --> remove
    end

    generate --> check
    check -->|"&nbsp;&nbsp;yes&nbsp;&nbsp;"| stop
    check -->|"&nbsp;&nbsp;no&nbsp;&nbsp;"| upload
    %% an arrow from "check" to the group wouldn't touch the diamond
    upload --> order

    classDef plain fill:none,stroke:#8b929c
    classDef yours fill:#466b99,stroke:#a9bdd6,color:#f3f4f6
    classDef step fill:#494d54,stroke:#a3a7ae,color:#f3f4f6
    classDef output fill:#397662,stroke:#9cc4b4,color:#f3f4f6
    classDef stop fill:#7a352c,stroke:#d9a199,color:#f3f4f6
```

Code: [`deploy.go`](internal/app/deploy.go), [`processor.go`](internal/app/processor.go)
