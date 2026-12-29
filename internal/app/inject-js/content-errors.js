(function() {
    updateContentErrorBar();
    window.addEventListener('pageshow', function(evt) {
        // when going back to a page, the browser may show it as it was left
        if (evt.persisted) {
            updateContentErrorBar();
        }
    });
})();

function updateContentErrorBar() {
    const xhr = new XMLHttpRequest();
    xhr.open('GET', '/content-errors', false);
    xhr.send();
    if (xhr.status === 200) {
        removeStickyBars('content-error-bar');
        renderContentErrorBar(JSON.parse(xhr.responseText));
    }
}

function renderContentErrorBar(contentErrors) {
    if (contentErrors.length) {
        const barEl = addStickyBar('error-bar content-error-bar', 'Content Errors');
        stickyBars().prepend(barEl);
        const listEl = addBarList(barEl);
        contentErrors.forEach(function(contentError) {
            const itemEl = document.createElement('li');
            if (contentError.source) {
                itemEl.append(createBarLink(contentError.source), ': ');
            }
            // not innerHTML: errors quote the content
            itemEl.append(contentError.text);
            listEl.appendChild(itemEl);
        });
    }
}
