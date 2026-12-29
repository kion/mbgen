const draftsPath = '/drafts/';
const siteViewCookie = 'mbgen-site-view';

// The view that this page was served in: when going back to it, another one may be selected by now.
const pageView = ':@@@:site-view:@@@:';

let draftList = {drafts: [], postsUrl: '/'};

// Set by the admin interface: with --watch-reload, there is nothing to click.
let onStateIconClick;

(function() {
    reloadIfViewChanged();
    loadDrafts();
    renderDraftPagesLine();
    window.addEventListener('pageshow', function(evt) {
        // when going back to a page, the browser may show it as it was left
        if (evt.persisted) {
            reloadIfViewChanged();
            updateDrafts();
        }
    });
})();

function loadDrafts() {
    const xhr = new XMLHttpRequest();
    xhr.open('GET', '/draft-list', false);
    xhr.send();
    if (xhr.status === 200) {
        draftList = JSON.parse(xhr.responseText);
    }
}

function updateDrafts() {
    loadDrafts();
    if (location.pathname === draftsPath && !draftList.drafts.length) {
        location.href = '/';
        return;
    }
    renderViewSwitch();
    renderDraftPagesLine();
    renderStateIcons();
}

function isDraft(type, id) {
    return draftList.drafts.some(function(draft) {
        return draft.type === type && draft.id === id;
    });
}

// Nothing is selected on the page of a single draft: it's none of the views, and each of them has to be clickable.
function currentView() {
    if (location.pathname === draftsPath) {
        return 'drafts';
    }
    const isDraftPage = draftList.drafts.some(function(draft) {
        return draft.url === location.pathname;
    });
    return isDraftPage ? '' : pageView;
}

// The buttons below the page header, which --watch-reload only has while there are drafts.
function pageControls() {
    let controlsEl = document.querySelector('.admin-create .admin-controls');
    if (!controlsEl) {
        const sectionEl = document.createElement('section');
        sectionEl.className = 'admin-create';
        controlsEl = document.createElement('section');
        controlsEl.className = 'admin-controls';
        sectionEl.appendChild(controlsEl);
        const headerEl = document.getElementsByTagName('header')[0];
        if (headerEl) {
            headerEl.after(sectionEl);
        } else {
            document.body.prepend(sectionEl);
        }
    }
    return controlsEl;
}

function renderViewSwitch() {
    const id = 'view-switch';
    const oldSwitchEl = document.getElementById(id);
    if (oldSwitchEl) {
        oldSwitchEl.remove();
    }
    const draftCnt = draftList.drafts.length;
    if (!draftCnt) {
        return;
    }
    const switchEl = document.createElement('div');
    switchEl.id = id;
    const selectedView = currentView();
    [
        {view: 'all', icon: 'fa-list', label: 'All', hint: 'Show everything, including drafts'},
        {view: 'published', icon: 'fa-eye', label: 'Published', hint: 'Show published pages/posts only, hide drafts'},
        {view: 'drafts', icon: 'fa-eye-slash', label: 'Drafts (' + draftCnt + ')', hint: 'Show drafts only (' + draftCnt + '), hide published pages/posts'},
    ].forEach(function({view, icon, label, hint}) {
        const selected = view === selectedView;
        const buttonEl = document.createElement('button');
        buttonEl.className = 'admin-btn' + (selected ? ' selected' : '');
        buttonEl.setAttribute('aria-pressed', String(selected));
        buttonEl.innerHTML = '<i class="fa-solid ' + icon + '"></i>';
        // the admin interface has other buttons in the same row, so there is no space for labels
        if (onStateIconClick) {
            buttonEl.title = hint;
        } else {
            buttonEl.append(label);
        }
        buttonEl.onclick = function() {
            selectView(view, selectedView);
        };
        switchEl.appendChild(buttonEl);
    });
    pageControls().insertBefore(switchEl, document.getElementById('admin-shared-media'));
}

function selectView(view, selectedView) {
    document.cookie = siteViewCookie + '=' + (view === 'published' ? view : 'all') + '; path=/; SameSite=Lax';
    if (view === selectedView) {
        return;
    }
    if (view === 'drafts') {
        location.href = draftsPath;
    } else if (selectedView === pageView) {
        location.reload();
    } else {
        location.href = draftList.postsUrl;
    }
}

function reloadIfViewChanged() {
    const isPublishedView = document.cookie.split('; ').includes(siteViewCookie + '=published');
    if (pageView !== (isPublishedView ? 'published' : 'all')) {
        location.reload();
    }
}

function renderDraftPagesLine() {
    const id = 'draft-pages';
    const oldLineEl = document.getElementById(id);
    if (oldLineEl) {
        oldLineEl.remove();
    }
    const draftPages = draftList.drafts.filter(function(draft) {
        return draft.type === 'page';
    });
    if (location.pathname !== draftsPath || !draftPages.length) {
        return;
    }
    const lineEl = document.createElement('section');
    lineEl.id = id;
    lineEl.append('Draft Pages: ');
    draftPages.forEach(function(draft, i) {
        if (i > 0) {
            lineEl.append(' · ');
        }
        const linkEl = document.createElement('a');
        linkEl.href = draft.url;
        // not innerHTML: titles are the user's text
        linkEl.textContent = draft.title;
        lineEl.appendChild(linkEl);
    });
    document.getElementsByTagName('main')[0].prepend(lineEl);
}

function renderStateIcons() {
    document.querySelectorAll('main .content-entry').forEach(renderStateIcon);
}

function renderStateIcon(entryEl) {
    const type = entryEl.getAttribute('data-type');
    const id = entryEl.getAttribute('id');
    const draft = isDraft(type, id);
    let iconEl = entryEl.querySelector(':scope > header .draft-state');
    if (!draft && !onStateIconClick) {
        if (iconEl) {
            iconEl.remove();
        }
        return;
    }
    if (!iconEl) {
        const linksEl = ensureContentEntryLinksEl(entryEl);
        iconEl = document.createElement(onStateIconClick ? 'a' : 'span');
        linksEl.insertBefore(iconEl, linksEl.querySelector('.admin-link'));
    }
    iconEl.className = (onStateIconClick ? 'admin-link ' : '') + 'draft-state ' + (draft ? 'draft' : 'published');
    // fa-fw: the two eyes differ in width, and themes switch between them on hover
    iconEl.innerHTML = '<i class="fa-solid fa-fw ' + (draft ? 'fa-eye-slash' : 'fa-eye') + '"></i>';
    iconEl.title = 'Draft';
    if (onStateIconClick) {
        iconEl.title = draft ? 'Publish this draft' : 'Unpublish (move to drafts)';
        iconEl.onclick = function() {
            onStateIconClick(type, id, draft);
        };
    }
}

// returns the content entry's own (direct child) header element, creating and prepending one if absent
// (a page without a title renders no header, but the icons still need one to live in);
// a descendant search would wrongly match nested headers,
// e.g. those of collection views embedded via the {collection:...} directive
function ensureContentEntryHeaderEl(contentEntryEl) {
    let headerEl = contentEntryEl.querySelector(':scope > header');
    if (!headerEl) {
        headerEl = document.createElement('header');
        headerEl.className = 'title';
        headerEl.innerHTML = '<span class="title"></span>';
        contentEntryEl.prepend(headerEl);
    }
    return headerEl;
}

function ensureContentEntryLinksEl(contentEntryEl) {
    const headerEl = ensureContentEntryHeaderEl(contentEntryEl);
    let linksEl = headerEl.getElementsByClassName('links')[0];
    if (!linksEl) {
        linksEl = document.createElement('span');
        linksEl.className = 'links';
        headerEl.appendChild(linksEl);
    }
    return linksEl;
}
