const linkBarsKey = 'link-bars';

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

function addStickyBar(className, title, hint, onClose) {
    const barEl = document.createElement('section');
    barEl.className = className;
    barEl.innerHTML =
        '<div class="caption">' +
            '<span class="title"></span>' +
            '<button class="close" title="Close"><i class="fa-solid fa-xmark"></i></button>' +
        '</div>' +
        '<div class="details">' +
            '<span class="hint"></span>' +
            '<ul></ul>' +
        '</div>';
    // not innerHTML: titles are the user's text
    barEl.getElementsByClassName('title')[0].textContent = title;
    barEl.getElementsByClassName('hint')[0].textContent = hint;
    barEl.getElementsByClassName('close')[0].onclick = onClose;
    stickyBars().appendChild(barEl);
    return barEl;
}

function removeStickyBars(className) {
    Array.from(stickyBars().getElementsByClassName(className)).forEach(function(barEl) {
        barEl.remove();
    });
}

// Stored by the browser, since the bar has to stay while its links are followed.
function showLinkBar(id, title, hint, links) {
    const bars = loadLinkBars();
    bars[id] = {title: title, hint: hint, links: links};
    sessionStorage.setItem(linkBarsKey, JSON.stringify(bars));
    renderLinkBars();
}

function closeLinkBar(id) {
    const bars = loadLinkBars();
    delete bars[id];
    sessionStorage.setItem(linkBarsKey, JSON.stringify(bars));
    renderLinkBars();
}

function loadLinkBars() {
    return JSON.parse(sessionStorage.getItem(linkBarsKey) || '{}');
}

function renderLinkBars() {
    removeStickyBars('link-bar');
    Object.entries(loadLinkBars()).forEach(function([id, bar]) {
        const barEl = addStickyBar('link-bar', bar.title, bar.hint, function() {
            closeLinkBar(id);
        });
        const listEl = barEl.getElementsByTagName('ul')[0];
        bar.links.forEach(function(link) {
            const linkEl = document.createElement('a');
            linkEl.href = link.url;
            linkEl.textContent = link.title;
            const itemEl = document.createElement('li');
            itemEl.appendChild(linkEl);
            listEl.appendChild(itemEl);
        });
    });
}
