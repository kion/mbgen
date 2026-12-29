const linkBarsKey = 'link-bars';
const newIdBarId = 'new-id-changes';

(function() {
    renderLinkBars();
    window.addEventListener('pageshow', function(evt) {
        // when going back to a page, the browser may show it as it was left
        if (evt.persisted) {
            renderLinkBars();
        }
    });
})();

// One element for all bars: separate sticky ones would cover each other.
function stickyBars() {
    let barsEl = document.getElementById('sticky-bars');
    if (!barsEl) {
        barsEl = document.createElement('section');
        barsEl.id = 'sticky-bars';
        document.body.appendChild(barsEl);
    }
    return barsEl;
}

function updateBars() {
    updateContentErrorBar();
    updateCleanUpBar();
}

// without onClose, the bar can't be closed
function addStickyBar(className, title, onClose) {
    const barEl = document.createElement('section');
    // for all bars: until `styles.css` is updated, which content errors hold up, only this class has readable links
    barEl.className = 'link-bar ' + className;
    barEl.innerHTML =
        '<div class="caption">' +
            '<span class="title"></span>' +
            (onClose ? '<button class="close" title="Close"><i class="fa-solid fa-xmark"></i></button>' : '') +
        '</div>' +
        '<div class="details"></div>';
    // not innerHTML: titles are the user's text
    barEl.getElementsByClassName('title')[0].textContent = title;
    if (onClose) {
        barEl.getElementsByClassName('close')[0].onclick = onClose;
    }
    stickyBars().appendChild(barEl);
    return barEl;
}

// returns the empty list below the hint
function addBarList(barEl, hint) {
    const detailsEl = barEl.getElementsByClassName('details')[0];
    if (hint) {
        const hintEl = document.createElement('div');
        hintEl.className = 'hint';
        hintEl.textContent = hint;
        detailsEl.appendChild(hintEl);
    }
    const listEl = document.createElement('ul');
    detailsEl.appendChild(listEl);
    return listEl;
}

function removeStickyBars(className) {
    Array.from(stickyBars().getElementsByClassName(className)).forEach(function(barEl) {
        barEl.remove();
    });
}

// Stored by the browser, since the bar has to stay while its links are followed.
// A section is {hint, links}, and a link without a URL is shown as text.
function showLinkBar(id, title, sections) {
    const bars = loadLinkBars();
    bars[id] = {title: title, sections: sections};
    saveLinkBars(bars);
}

function closeLinkBar(id) {
    const bars = loadLinkBars();
    delete bars[id];
    saveLinkBars(bars);
}

function saveLinkBars(bars) {
    sessionStorage.setItem(linkBarsKey, JSON.stringify(bars));
    renderLinkBars();
}

// Changes of several drafts share one bar, until it's closed.
function addNewIdChanges(changes) {
    const bar = loadLinkBars()[newIdBarId];
    const sections = [
        {hint: 'Links updated in:', links: changes.linksUpdatedIn},
        {hint: 'Files renamed:', links: changes.renamedFiles},
    ];
    if (bar) {
        sections.forEach(function(section) {
            const old = bar.sections.find(function(barSection) {
                return barSection.hint === section.hint;
            });
            section.links = mergeLinks(old ? old.links : [], section.links, changes);
        });
    }
    const changed = changes.linksUpdatedIn.length || changes.renamedFiles.length;
    if (!bar && !changed) {
        return;
    }
    let title = bar ? bar.title : 'New ID Changes: ';
    if (changed) {
        title += (bar ? ', ' : '') + changes.oldId + ' is now ' + changes.newId;
    }
    showLinkBar(newIdBarId, title, sections.filter(function(section) {
        return section.links.length;
    }));
}

function mergeLinks(oldLinks, newLinks, changes) {
    const links = oldLinks.map(function(link) {
        return link.url === changes.oldUrl ? {title: link.title, url: changes.url} : link;
    });
    newLinks.forEach(function(link) {
        const i = links.findIndex(function(other) {
            return link.url ? other.url === link.url : other.title === link.title;
        });
        if (i < 0) {
            links.push(link);
        } else {
            links[i] = link;
        }
    });
    return links;
}

function loadLinkBars() {
    return JSON.parse(sessionStorage.getItem(linkBarsKey) || '{}');
}

function renderLinkBars() {
    removeStickyBars('warning-bar');
    Object.entries(loadLinkBars()).forEach(function([id, bar]) {
        const barEl = addStickyBar('warning-bar', bar.title, function() {
            closeLinkBar(id);
        });
        // bars stored by an older version have a single list
        (bar.sections || [bar]).forEach(function(section) {
            const listEl = addBarList(barEl, section.hint);
            section.links.forEach(function(link) {
                const itemEl = document.createElement('li');
                itemEl.appendChild(createBarLink(link));
                listEl.appendChild(itemEl);
            });
        });
    });
}

function createBarLink(link) {
    const linkEl = document.createElement(link.url ? 'a' : 'span');
    if (link.url) {
        linkEl.href = link.url;
    }
    linkEl.textContent = link.title;
    return linkEl;
}
